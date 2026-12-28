package obs

import (
	"errors"
	"fmt"
	"github.com/charmbracelet/log"
	"slices"
	"time"

	"github.com/andreykaipov/goobs/api/requests/inputs"
	"github.com/andreykaipov/goobs/api/requests/mediainputs"
	"github.com/andreykaipov/goobs/api/requests/outputs"
	"github.com/andreykaipov/goobs/api/requests/scenes"
	"github.com/andreykaipov/goobs/api/requests/transitions"
	"github.com/andreykaipov/goobs/api/typedefs"
)

// ErrNoReplayBuffer means OBS's replay buffer isn't running, so no clip can
// be saved.
var ErrNoReplayBuffer = errors.New("OBS's replay buffer isn't on: turn it on in Settings → Output → Replay Buffer, then click Start Replay Buffer")

// SaveReplay saves OBS's replay buffer, the last seconds of the stream, to a
// file, and returns its path.
func SaveReplay() (string, error) {
	c, err := Client()
	if err != nil {
		return "", err
	}
	status, err := c.Outputs.GetReplayBufferStatus()
	if err != nil {
		return "", fmt.Errorf("replay buffer: %w", err)
	}
	if !status.OutputActive {
		return "", ErrNoReplayBuffer
	}
	before, _ := c.Outputs.GetLastReplayBufferReplay()
	if _, err := c.Outputs.SaveReplayBuffer(); err != nil {
		return "", fmt.Errorf("save replay: %w", err)
	}
	// OBS writes the file in the background: wait for it to name a new one.
	for range 40 {
		time.Sleep(250 * time.Millisecond)
		last, err := c.Outputs.GetLastReplayBufferReplay(&outputs.GetLastReplayBufferReplayParams{})
		if err == nil && last.SavedReplayPath != "" && (before == nil || last.SavedReplayPath != before.SavedReplayPath) {
			return last.SavedReplayPath, nil
		}
	}
	return "", errors.New("OBS didn't say where it saved the replay")
}

// Clip is a saved replay to play on stream.
type Clip struct {
	File string
	// Caption says what it shows, under REPLAY: "" for none.
	Caption string
	// Last is how much of the end of the file to play, as a replay buffer
	// saves more than the moment: 0 plays it all.
	Last time.Duration
}

// clearFor is how long a media source is left without a file before the
// next is loaded.
const clearFor = 300 * time.Millisecond

// stingerLength is how long the stinger plays, to wait for before putting
// the transition back.
const stingerLength = 900 * time.Millisecond

// PlayClips switches to a scene and plays each clip in a media source on it,
// one after another, then switches back. With the stinger transition, it
// goes both ways through that, then puts back the transition that was set.
func PlayClips(scene, media string, clips []Clip) error {
	c, err := Client()
	if err != nil {
		return err
	}
	current, err := c.Scenes.GetCurrentProgramScene()
	if err != nil {
		return fmt.Errorf("current scene: %w", err)
	}
	if transition, ok := useStinger(); ok {
		defer restoreTransition(transition)
	}
	for i, clip := range clips {
		if err := load(media, clip); err != nil {
			return err
		}
		if i == 0 {
			if _, err := c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(scene)); err != nil {
				return fmt.Errorf("switch to %q: %w", scene, err)
			}
			defer c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(current.SceneName))
		}
		if err := waitForEnd(media); err != nil {
			return err
		}
	}
	return nil
}

// load starts a clip in a media source, from Last before its end, with its
// caption.
func load(media string, clip Clip) error {
	c, _ := Client()
	// The caption is optional: a scene made by hand may not have one.
	c.Inputs.SetInputSettings(inputs.NewSetInputSettingsParams().
		WithInputName(ReplayCaption).WithInputSettings(map[string]any{"text": clip.Caption}).WithOverlay(true))
	// A new file plays at once. The same file again, or a restart while it
	// opens, can leave the source stuck at its first frame: clear it first.
	for i, file := range []string{"", clip.File} {
		if i > 0 {
			time.Sleep(clearFor) // or OBS takes both changes as one
		}
		if _, err := c.Inputs.SetInputSettings(inputs.NewSetInputSettingsParams().
			WithInputName(media).
			WithInputSettings(map[string]any{"local_file": file, "is_local_file": true, "restart_on_activate": false}).
			WithOverlay(true)); err != nil {
			return fmt.Errorf("load %s into %q: %w", clip.File, media, err)
		}
	}
	// Once it plays, its cursor moving, start it Last before its end.
	last := -1.0
	for i := range 60 {
		status, err := c.MediaInputs.GetMediaInputStatus(mediainputs.NewGetMediaInputStatusParams().WithInputName(media))
		moving := err == nil && status.MediaState == "OBS_MEDIA_STATE_PLAYING" && last >= 0 && status.MediaCursor > last
		if err == nil {
			last = status.MediaCursor
		}
		if moving && status.MediaDuration > 0 {
			if from := status.MediaDuration - float64(clip.Last.Milliseconds()); clip.Last > 0 && from > status.MediaCursor {
				c.MediaInputs.SetMediaInputCursor(mediainputs.NewSetMediaInputCursorParams().WithInputName(media).WithMediaCursor(from))
			}
			return nil
		}
		if i == 20 { // a second and it hasn't started
			c.MediaInputs.TriggerMediaInputAction(mediainputs.NewTriggerMediaInputActionParams().
				WithInputName(media).WithMediaAction("OBS_WEBSOCKET_MEDIA_INPUT_ACTION_RESTART"))
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("%q didn't play %s", media, clip.File)
}

// restoreTransition puts back the transition the stinger replaced, once the
// stinger has played out: OBS takes the change without complaint while a
// transition plays, and then forgets it.
func restoreTransition(name string) {
	c, _ := Client()
	time.Sleep(stingerLength)
	for range 15 {
		cursor, err := c.Transitions.GetCurrentSceneTransitionCursor()
		if err == nil && cursor.TransitionCursor > 0 && cursor.TransitionCursor < 1 {
			time.Sleep(100 * time.Millisecond) // still playing
			continue
		}
		c.Transitions.SetCurrentSceneTransition(transitions.NewSetCurrentSceneTransitionParams().WithTransitionName(name))
		time.Sleep(100 * time.Millisecond)
		if now, err := c.Transitions.GetCurrentSceneTransition(); err == nil && now.TransitionName == name {
			return
		}
	}
	log.Warn("Couldn't put back OBS's transition after the replays: pick it again in OBS", "transition", name)
}

// useStinger makes the stinger the transition, if OBS has it, and returns
// the one it replaced.
func useStinger() (string, bool) {
	c, _ := Client()
	list, err := c.Transitions.GetSceneTransitionList()
	if err != nil || list.CurrentSceneTransitionName == Stinger {
		return "", false
	}
	if !slices.ContainsFunc(list.Transitions, func(t *typedefs.Transition) bool { return t.TransitionName == Stinger }) {
		return "", false
	}
	if _, err := c.Transitions.SetCurrentSceneTransition(transitions.NewSetCurrentSceneTransitionParams().WithTransitionName(Stinger)); err != nil {
		return "", false
	}
	return list.CurrentSceneTransitionName, true
}

// waitForEnd waits for a media source to finish playing, for at most a minute.
func waitForEnd(media string) error {
	c, err := Client()
	if err != nil {
		return err
	}
	time.Sleep(500 * time.Millisecond) // let it start
	for range 240 {
		status, err := c.MediaInputs.GetMediaInputStatus(mediainputs.NewGetMediaInputStatusParams().WithInputName(media))
		if err != nil {
			return fmt.Errorf("media status of %q: %w", media, err)
		}
		switch status.MediaState {
		case "OBS_MEDIA_STATE_ENDED", "OBS_MEDIA_STATE_STOPPED", "OBS_MEDIA_STATE_NONE":
			return nil
		case "OBS_MEDIA_STATE_ERROR":
			return fmt.Errorf("%q couldn't play the clip", media)
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

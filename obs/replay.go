package obs

import (
	"errors"
	"fmt"
	"github.com/charmbracelet/log"
	"math"
	"slices"
	"time"

	"github.com/andreykaipov/goobs/api/requests/inputs"
	"github.com/andreykaipov/goobs/api/requests/mediainputs"
	"github.com/andreykaipov/goobs/api/requests/outputs"
	"github.com/andreykaipov/goobs/api/requests/sceneitems"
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
	// Last is how much of the end of the file to play, as a replay buffer
	// saves more than the moment: 0 plays it all.
	Last time.Duration
}

// clearFor is how long a media source is left without a file before the
// next is loaded.
const clearFor = 300 * time.Millisecond

// coverLead is how long before the last clip ends the transition back
// starts: the stinger covers the screen 0.4 s in, and a fade is about as
// long.
const coverLead = 500 * time.Millisecond

// stingerLength is how long the stinger plays, to wait for before putting
// the transition back.
const stingerLength = 900 * time.Millisecond

// PlayClips switches to a scene and plays each clip in a media source on it,
// one after another, then switches back. With the stinger transition, it
// goes both ways through that, then puts back the transition that was set.
// With a second media source, named media + " 2", each clip is loaded in
// the hidden one while the last plays, so there's no gap between them.
func PlayClips(scene, media string, clips []Clip) error {
	if len(clips) == 0 {
		return nil
	}
	c, err := Client()
	if err != nil {
		return err
	}
	current, err := c.Scenes.GetCurrentProgramScene()
	if err != nil {
		return fmt.Errorf("current scene: %w", err)
	}
	players := []string{media}
	if _, err := itemID(scene, media+" 2"); err == nil {
		players = append(players, media+" 2")
	}
	enable := func(p string, on bool) {
		if id, err := itemID(scene, p); err == nil {
			_, err := c.SceneItems.SetSceneItemEnabled(sceneitems.NewSetSceneItemEnabledParams().
				WithSceneName(scene).WithSceneItemId(id).WithSceneItemEnabled(on))
			warnIf(err, "Couldn't show or hide a replay player", "source", p, "shown", on)
		}
	}
	// underneath puts a player under the other, shown: hidden, a source has
	// nothing to draw for a frame once it's shown again.
	underneath := func(p string) {
		if id, err := itemID(scene, p); err == nil {
			_, err := c.SceneItems.SetSceneItemIndex(sceneitems.NewSetSceneItemIndexParams().
				WithSceneName(scene).WithSceneItemId(id).WithSceneItemIndex(0))
			warnIf(err, "Couldn't put a replay player underneath", "source", p)
		}
		enable(p, true)
	}

	if transition, ok := useStinger(); ok {
		defer restoreTransition(transition)
	}
	if err := load(players[0], clips[0]); err != nil {
		return err
	}
	enable(players[0], true)
	for _, p := range players[1:] {
		enable(p, false)
	}
	if _, err := c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(scene)); err != nil {
		return fmt.Errorf("switch to %q: %w", scene, err)
	}
	defer func() {
		_, err := c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(current.SceneName))
		warnIf(err, "Couldn't switch back from the replays: switch scenes in OBS", "scene", current.SceneName)
	}()

	for i := range clips {
		playing := players[i%len(players)]
		last := i == len(clips)-1
		ready := false // the next clip is waiting, paused, in the other player
		if !last && len(players) == 2 {
			other := players[(i+1)%2]
			underneath(other)
			if err := cue(other, clips[i+1]); err == nil {
				ready = true
			} else {
				log.Warn("Couldn't load the next replay ahead", "err", err)
			}
		}
		// The last clip goes as the transition covers its end: once it ends,
		// the scene is empty, and black.
		lead := time.Duration(0)
		if last {
			lead = coverLead
		}
		if err := waitForEnd(playing, lead); err != nil {
			return err
		}
		if last {
			break
		}
		next := (i + 1) % len(players)
		if !ready {
			if err := load(players[next], clips[i+1]); err != nil {
				return err
			}
		}
		if ready {
			// A pause can land late, after the clip played on: check it's at
			// its start.
			if err := seekToStart(players[next], clips[i+1]); err != nil {
				log.Warn("Couldn't start the next replay at its moment", "err", err)
			}
		}
		mediaAction(players[next], "OBS_WEBSOCKET_MEDIA_INPUT_ACTION_PLAY")
		if players[next] != playing {
			enable(playing, false) // uncovering the next
			mediaAction(playing, "OBS_WEBSOCKET_MEDIA_INPUT_ACTION_STOP")
		}
	}
	return nil
}

// cue loads a clip in a media source and pauses it at its start, to play
// when the clip before ends.
func cue(media string, clip Clip) error {
	if err := load(media, clip); err != nil {
		return err
	}
	c, _ := Client()
	for range 20 {
		mediaAction(media, "OBS_WEBSOCKET_MEDIA_INPUT_ACTION_PAUSE")
		time.Sleep(100 * time.Millisecond)
		status, err := c.MediaInputs.GetMediaInputStatus(mediainputs.NewGetMediaInputStatusParams().WithInputName(media))
		if err != nil || status.MediaState != "OBS_MEDIA_STATE_PAUSED" {
			continue
		}
		return seekToStart(media, clip)
	}
	return fmt.Errorf("%q wouldn't pause %s", media, clip.File)
}

// seekToStart puts a paused clip at its start, Last before its end, and
// checks it's there.
func seekToStart(media string, clip Clip) error {
	c, _ := Client()
	for range 10 {
		status, err := c.MediaInputs.GetMediaInputStatus(mediainputs.NewGetMediaInputStatusParams().WithInputName(media))
		if err != nil || status.MediaDuration <= 0 {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		from := 0.0
		if clip.Last > 0 {
			from = max(0, status.MediaDuration-float64(clip.Last.Milliseconds()))
		}
		if math.Abs(status.MediaCursor-from) < 250 {
			return nil
		}
		if status.MediaState != "OBS_MEDIA_STATE_PAUSED" {
			mediaAction(media, "OBS_WEBSOCKET_MEDIA_INPUT_ACTION_PAUSE")
		}
		// The loop reads the cursor back, so a failure here is tried again.
		_, _ = c.MediaInputs.SetMediaInputCursor(mediainputs.NewSetMediaInputCursorParams().WithInputName(media).WithMediaCursor(from))
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("%q wouldn't go to the start of %s", media, clip.File)
}

// itemID is the ID of a source's item in a scene.
func itemID(scene, source string) (int, error) {
	c, _ := Client()
	r, err := c.SceneItems.GetSceneItemId(sceneitems.NewGetSceneItemIdParams().WithSceneName(scene).WithSourceName(source))
	if err != nil {
		return 0, err
	}
	return r.SceneItemId, nil
}

func mediaAction(media, action string) {
	c, _ := Client()
	_, err := c.MediaInputs.TriggerMediaInputAction(mediainputs.NewTriggerMediaInputActionParams().WithInputName(media).WithMediaAction(action))
	warnIf(err, "OBS didn't take a media action", "source", media, "action", action)
}

// warnIf logs an OBS request that failed where the replays carry on anyway.
func warnIf(err error, msg string, keyvals ...any) {
	if err != nil {
		log.Warn(msg, append(keyvals, "err", err)...)
	}
}

// load starts a clip in a media source, from Last before its end.
func load(media string, clip Clip) error {
	c, _ := Client()
	// A new file plays at once. The same file again, or a restart while it
	// opens, can leave the source stuck at its first frame: clear it first,
	// but only then, as the scene is black while it's clear.
	files := []string{clip.File}
	if now, err := c.Inputs.GetInputSettings(inputs.NewGetInputSettingsParams().WithInputName(media)); err != nil || now.InputSettings["local_file"] == clip.File {
		files = []string{"", clip.File}
	}
	for i, file := range files {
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
				_, err := c.MediaInputs.SetMediaInputCursor(mediainputs.NewSetMediaInputCursorParams().WithInputName(media).WithMediaCursor(from))
				warnIf(err, "Couldn't skip a replay ahead to its moment", "source", media)
			}
			return nil
		}
		if i == 20 { // a second and it hasn't started
			// The loop reads the state back: if this fails, it times out below.
			_, _ = c.MediaInputs.TriggerMediaInputAction(mediainputs.NewTriggerMediaInputActionParams().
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
		// Read back below, and tried again if it didn't take.
		_, _ = c.Transitions.SetCurrentSceneTransition(transitions.NewSetCurrentSceneTransitionParams().WithTransitionName(name))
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

// waitForEnd waits until a media source is within lead of the end of what
// it plays, or has finished, for at most a minute.
func waitForEnd(media string, lead time.Duration) error {
	c, err := Client()
	if err != nil {
		return err
	}
	time.Sleep(500 * time.Millisecond) // let it start
	for range 600 {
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
		if lead > 0 && status.MediaDuration > 0 && status.MediaCursor >= status.MediaDuration-float64(lead.Milliseconds()) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

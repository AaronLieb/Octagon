package obs

import (
	"errors"
	"fmt"
	"time"

	"github.com/andreykaipov/goobs/api/requests/inputs"
	"github.com/andreykaipov/goobs/api/requests/mediainputs"
	"github.com/andreykaipov/goobs/api/requests/outputs"
	"github.com/andreykaipov/goobs/api/requests/scenes"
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

// PlayClips switches to a scene, plays each file in a media source on it one
// after another, then switches back to the scene that was showing.
func PlayClips(scene, media string, files []string) error {
	c, err := Client()
	if err != nil {
		return err
	}
	current, err := c.Scenes.GetCurrentProgramScene()
	if err != nil {
		return fmt.Errorf("current scene: %w", err)
	}
	if _, err := c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(scene)); err != nil {
		return fmt.Errorf("switch to %q: %w", scene, err)
	}
	defer c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(current.SceneName))

	for _, f := range files {
		if _, err := c.Inputs.SetInputSettings(inputs.NewSetInputSettingsParams().
			WithInputName(media).
			WithInputSettings(map[string]any{"local_file": f, "is_local_file": true, "restart_on_activate": false}).
			WithOverlay(true)); err != nil {
			return fmt.Errorf("load %s into %q: %w", f, media, err)
		}
		if _, err := c.MediaInputs.TriggerMediaInputAction(mediainputs.NewTriggerMediaInputActionParams().
			WithInputName(media).
			WithMediaAction("OBS_WEBSOCKET_MEDIA_INPUT_ACTION_RESTART")); err != nil {
			return fmt.Errorf("play %s: %w", f, err)
		}
		if err := waitForEnd(media); err != nil {
			return err
		}
	}
	return nil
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

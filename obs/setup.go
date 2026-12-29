package obs

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/andreykaipov/goobs/api/requests/config"
	"github.com/andreykaipov/goobs/api/requests/inputs"
	"github.com/andreykaipov/goobs/api/requests/sceneitems"
	"github.com/andreykaipov/goobs/api/requests/scenes"
	"github.com/andreykaipov/goobs/api/requests/transitions"
	"github.com/andreykaipov/goobs/api/typedefs"
)

// The replay scene SetupReplays makes, and what is in it.
const (
	ReplayScene  = "Replays"
	ReplayMedia  = "Replay"       // plays the clips, full screen
	ReplayMediaB = "Replay 2"     // and the next, loaded while the last plays
	ReplayTag    = "Replay Tag"   // the REPLAY plate, bottom right
	ReplaySound  = "Replay Sound" // plays as the scene comes on: replays start
	// oldCaption was a line under REPLAY saying what the clip was: setup
	// removes it, as the plate alone says it's a replay.
	oldCaption = "Replay Caption"
	// Stinger is the transition into and out of replays. OBS's WebSocket
	// can't make transitions, so a TO adds it once by hand.
	Stinger = "Replay Stinger"
)

// The stinger switches scenes 450 ms in, while it covers the screen: as
// tools/obs/replay_assets.py.
const stingerPointMS = 450

//go:embed assets/replay-tag.png assets/replay-sound.wav assets/stinger.webm
var assets embed.FS

// Setup is what SetupReplays did, and what is left to do by hand.
type Setup struct {
	Made         []string // what it added to OBS
	Removed      []string // what it took out, as no longer used
	Assets       string   // where the tag and stinger were written
	StingerFile  string
	StingerReady bool // the stinger transition exists and plays StingerFile
	ReplayBuffer string
}

// SetupReplays makes the replay scene: a media source for the clips, full
// screen, and the REPLAY plate over it, with a sound as it comes on: the clip as it was
// recorded. It writes the plate, the sound and the stinger to dir, turns on the replay
// buffer, and points the stinger transition at its file if a TO has added
// it. It can be run again: it adds only what is missing.
func SetupReplays(dir string) (Setup, error) {
	out := Setup{Assets: dir}
	c, err := Client()
	if err != nil {
		return out, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return out, fmt.Errorf("make %s: %w", dir, err)
	}
	for _, name := range []string{"replay-tag.png", "replay-sound.wav", "stinger.webm"} {
		data, _ := assets.ReadFile("assets/" + name)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return out, fmt.Errorf("write %s: %w", name, err)
		}
	}
	out.StingerFile = filepath.Join(dir, "stinger.webm")

	list, err := c.Scenes.GetSceneList()
	if err != nil {
		return out, fmt.Errorf("scenes: %w", err)
	}
	if !slices.ContainsFunc(list.Scenes, func(s *typedefs.Scene) bool { return s.SceneName == ReplayScene }) {
		if _, err := c.Scenes.CreateScene(scenes.NewCreateSceneParams().WithSceneName(ReplayScene)); err != nil {
			return out, fmt.Errorf("make the %q scene: %w", ReplayScene, err)
		}
		out.Made = append(out.Made, "scene "+ReplayScene)
	}

	// Bottom to top: the clips, the plate, and the sound, which OBS plays
	// from its start each time the scene goes on air, so once as a set's
	// replays start, not at each clip.
	media := map[string]any{
		"is_local_file": true, "local_file": "", "looping": false,
		"restart_on_activate": false, "close_when_inactive": false, "hw_decode": true,
	}
	full := transform(0, 0)
	full.BoundsType, full.BoundsWidth, full.BoundsHeight = "OBS_BOUNDS_SCALE_INNER", 1920, 1080
	full.BoundsAlignment = 0 // in the middle of the screen
	sources := []struct {
		name, kind string
		settings   map[string]any
		at         *typedefs.SceneItemTransform
	}{
		{ReplayMedia, "ffmpeg_source", media, full},
		{ReplayMediaB, "ffmpeg_source", media, full},
		{ReplayTag, "image_source", map[string]any{"file": filepath.Join(dir, "replay-tag.png")}, transform(0, 0)},
		{ReplaySound, "ffmpeg_source", map[string]any{
			"is_local_file": true, "local_file": filepath.Join(dir, "replay-sound.wav"), "looping": false,
			"restart_on_activate": true, "close_when_inactive": false,
		}, transform(0, 0)},
	}
	for _, s := range sources {
		made, err := addSource(ReplayScene, s.name, s.kind, s.settings, s.at)
		if err != nil {
			return out, err
		}
		if made {
			out.Made = append(out.Made, s.name)
		}
	}

	// A scene made before has a caption under REPLAY: the plate says enough.
	if _, err := c.Inputs.GetInputSettings(inputs.NewGetInputSettingsParams().WithInputName(oldCaption)); err == nil {
		if _, err := c.Inputs.RemoveInput(inputs.NewRemoveInputParams().WithInputName(oldCaption)); err != nil {
			return out, fmt.Errorf("remove %q: %w", oldCaption, err)
		}
		out.Removed = append(out.Removed, oldCaption)
	}

	// A scene made before the second player has it on top: put it with the first.
	if id, err := itemID(ReplayScene, ReplayMediaB); err == nil {
		c.SceneItems.SetSceneItemIndex(sceneitems.NewSetSceneItemIndexParams().WithSceneName(ReplayScene).WithSceneItemId(id).WithSceneItemIndex(1))
	}

	out.ReplayBuffer, err = replayBufferOn()
	if err != nil {
		return out, err
	}
	out.StingerReady, err = pointStinger(out.StingerFile)
	return out, err
}

// HasScene says whether OBS has a scene.
func HasScene(name string) (bool, error) {
	c, err := Client()
	if err != nil {
		return false, err
	}
	list, err := c.Scenes.GetSceneList()
	if err != nil {
		return false, fmt.Errorf("scenes: %w", err)
	}
	return slices.ContainsFunc(list.Scenes, func(s *typedefs.Scene) bool { return s.SceneName == name }), nil
}

// alignTopLeft is OBS_ALIGN_TOP | OBS_ALIGN_LEFT: positions are of the top
// left corner. OBS's 0 is the middle.
const alignTopLeft = 5

func transform(x, y float64) *typedefs.SceneItemTransform {
	return &typedefs.SceneItemTransform{PositionX: x, PositionY: y, ScaleX: 1, ScaleY: 1, Alignment: alignTopLeft,
		BoundsType: "OBS_BOUNDS_NONE", BoundsWidth: 1, BoundsHeight: 1, BoundsAlignment: alignTopLeft}
}

// addSource puts a source in a scene, making it if there's no source of that
// name, and places it, even if it was there. It reports whether it added it.
func addSource(scene, name, kind string, settings map[string]any, at *typedefs.SceneItemTransform) (bool, error) {
	c, _ := Client()
	items, err := c.SceneItems.GetSceneItemList(sceneitems.NewGetSceneItemListParams().WithSceneName(scene))
	if err != nil {
		return false, fmt.Errorf("sources of %q: %w", scene, err)
	}
	var id int
	made := false
	existing, err := c.Inputs.GetInputSettings(inputs.NewGetInputSettingsParams().WithInputName(name))
	in := slices.IndexFunc(items.SceneItems, func(i *typedefs.SceneItem) bool { return i.SourceName == name })
	switch {
	case in >= 0 && err == nil && existing.InputKind == kind:
		id = items.SceneItems[in].SceneItemID
	case err == nil && existing.InputKind != kind:
		return false, fmt.Errorf("OBS has a source called %q that isn't a %s: rename it, and run this again", name, kind)
	case err == nil:
		r, err := c.SceneItems.CreateSceneItem(sceneitems.NewCreateSceneItemParams().WithSceneName(scene).WithSourceName(name))
		if err != nil {
			return false, fmt.Errorf("add %q to %q: %w", name, scene, err)
		}
		id, made = r.SceneItemId, true
	default:
		r, err := c.Inputs.CreateInput(inputs.NewCreateInputParams().
			WithSceneName(scene).WithInputName(name).WithInputKind(kind).WithInputSettings(settings).WithSceneItemEnabled(true))
		if err != nil {
			return false, fmt.Errorf("make %q: %w", name, err)
		}
		id, made = r.SceneItemId, true
	}
	if kind == "image_source" && !made {
		// OBS keeps an image it has read: make it read the new one.
		for _, file := range []string{"", settings["file"].(string)} {
			if _, err := c.Inputs.SetInputSettings(inputs.NewSetInputSettingsParams().
				WithInputName(name).WithInputSettings(map[string]any{"file": file}).WithOverlay(true)); err != nil {
				return false, fmt.Errorf("update %q: %w", name, err)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if _, err := c.SceneItems.SetSceneItemTransform(sceneitems.NewSetSceneItemTransformParams().
		WithSceneName(scene).WithSceneItemId(id).WithSceneItemTransform(at)); err != nil {
		return false, fmt.Errorf("place %q: %w", name, err)
	}
	return made, nil
}

// replayBufferOn turns on and starts the replay buffer, which clips are
// saved from, and says how long it keeps.
func replayBufferOn() (string, error) {
	c, _ := Client()
	param := func(cat, name string) string {
		r, err := c.Config.GetProfileParameter(&config.GetProfileParameterParams{ParameterCategory: &cat, ParameterName: &name})
		if err != nil {
			return ""
		}
		return r.ParameterValue
	}
	cat := "SimpleOutput"
	if param("Output", "Mode") == "Advanced" {
		cat = "AdvOut"
	}
	if param(cat, "RecRB") != "true" {
		name, on := "RecRB", "true"
		if _, err := c.Config.SetProfileParameter(&config.SetProfileParameterParams{ParameterCategory: &cat, ParameterName: &name, ParameterValue: &on}); err != nil {
			return "", fmt.Errorf("turn on the replay buffer: %w", err)
		}
	}
	status, err := c.Outputs.GetReplayBufferStatus()
	if err != nil || !status.OutputActive {
		if _, err := c.Outputs.StartReplayBuffer(); err != nil {
			return "", fmt.Errorf("OBS's replay buffer won't start, as OBS only takes the setting from its Settings window: in Settings, Output, tick Enable Replay Buffer (it may already be ticked), click OK, then run this again (%v)", err)
		}
	}
	return fmt.Sprintf("on, keeping the last %s s", param(cat, "RecRBTime")), nil
}

// pointStinger sets the stinger transition to play file, if it exists. OBS
// only changes the settings of the current transition, so it is made current
// for a moment.
func pointStinger(file string) (bool, error) {
	c, _ := Client()
	list, err := c.Transitions.GetSceneTransitionList()
	if err != nil {
		return false, fmt.Errorf("transitions: %w", err)
	}
	i := slices.IndexFunc(list.Transitions, func(t *typedefs.Transition) bool { return t.TransitionName == Stinger })
	if i < 0 {
		return false, nil
	}
	if list.Transitions[i].TransitionKind != "obs_stinger_transition" {
		return false, fmt.Errorf("the %q transition isn't a Stinger: remove it, add a Stinger called %q, and run this again", Stinger, Stinger)
	}
	current := list.CurrentSceneTransitionName
	if _, err := c.Transitions.SetCurrentSceneTransition(transitions.NewSetCurrentSceneTransitionParams().WithTransitionName(Stinger)); err != nil {
		return false, fmt.Errorf("pick the stinger: %w", err)
	}
	_, err = c.Transitions.SetCurrentSceneTransitionSettings(transitions.NewSetCurrentSceneTransitionSettingsParams().
		WithTransitionSettings(map[string]any{"path": file, "transition_point_type": 0, "transition_point": stingerPointMS}).WithOverlay(true))
	if _, rerr := c.Transitions.SetCurrentSceneTransition(transitions.NewSetCurrentSceneTransitionParams().WithTransitionName(current)); rerr != nil && err == nil {
		err = rerr
	}
	if err != nil {
		return false, fmt.Errorf("set up the stinger: %w", err)
	}
	return true, nil
}

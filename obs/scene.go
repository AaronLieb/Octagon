package obs

import (
	"fmt"

	"github.com/andreykaipov/goobs/api/requests/scenes"
	"github.com/charmbracelet/log"
)

// The scenes the watcher switches between, made by hand in OBS.
const (
	GameScene   = "Octagon"
	CameraScene = "Player Cam Full"
)

// SwitchScene goes from one scene to another with OBS's current transition,
// and does nothing if OBS is on any other scene.
func SwitchScene(from, to string) error {
	c, err := Client()
	if err != nil {
		return err
	}
	current, err := c.Scenes.GetCurrentProgramScene()
	if err != nil {
		return fmt.Errorf("current scene: %w", err)
	}
	if current.SceneName != from {
		log.Debug("Leaving OBS's scene alone", "scene", current.SceneName, "wanted", to)
		return nil
	}
	if _, err := c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(to)); err != nil {
		return fmt.Errorf("switch to %q: %w", to, err)
	}
	log.Info("Switched scenes", "from", from, "to", to)
	return nil
}

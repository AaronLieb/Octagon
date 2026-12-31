package stream

import (
	"github.com/AaronLieb/octagon/obs"
	"github.com/AaronLieb/octagon/watcher"
	"github.com/charmbracelet/log"
)

type scenes struct {
	game, camera string
	change       func(from, to string) error
}

func (s scenes) ShowCamera() error { return s.change(s.game, s.camera) }
func (s scenes) ShowGame() error   { return s.change(s.camera, s.game) }

// pickScenes is nil if OBS, asked through has, lacks either scene.
func pickScenes(game, camera string, has func(string) (bool, error)) (watcher.Scenes, error) {
	for _, name := range []string{game, camera} {
		ok, err := has(name)
		if err != nil {
			return nil, err
		}
		if !ok {
			log.Warn("Not showing the players between games: OBS has no such scene. Make it, name yours with --game-scene and --camera-scene, or pass --no-camera", "scene", name)
			return nil, nil
		}
	}
	return scenes{game, camera, obs.SwitchScene}, nil
}

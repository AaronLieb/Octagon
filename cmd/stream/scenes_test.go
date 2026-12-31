package stream

import (
	"errors"
	"slices"
	"testing"

	"github.com/AaronLieb/octagon/obs"
)

func TestScenesSwitchBetweenTheGameAndTheCamera(t *testing.T) {
	var got [][2]string
	s := scenes{"Game", "Camera", func(from, to string) error {
		got = append(got, [2]string{from, to})
		return nil
	}}
	if err := errors.Join(s.ShowCamera(), s.ShowGame()); err != nil {
		t.Fatal(err)
	}
	if want := [][2]string{{"Game", "Camera"}, {"Camera", "Game"}}; !slices.Equal(got, want) {
		t.Errorf("switched %v, want %v", got, want)
	}
}

func TestPickScenes(t *testing.T) {
	noOBS := errors.New("no OBS")
	for _, tc := range []struct {
		name  string
		scene []string
		err   error
		want  bool
	}{
		{"both", []string{obs.GameScene, obs.CameraScene}, nil, true},
		{"no camera", []string{obs.GameScene}, nil, false},
		{"no game", []string{obs.CameraScene}, nil, false},
		{"OBS gone", nil, noOBS, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pickScenes(obs.GameScene, obs.CameraScene, func(name string) (bool, error) {
				return slices.Contains(tc.scene, name), tc.err
			})
			if !errors.Is(err, tc.err) || (got != nil) != tc.want {
				t.Errorf("pickScenes = %v, %v; want scenes: %v, error %v", got, err, tc.want, tc.err)
			}
		})
	}
}

package obs

import (
	"os"
	"testing"

	"github.com/andreykaipov/goobs/api/requests/scenes"
)

// TestLiveSwitchScene switches a running OBS to the camera and back. Don't
// run it while streaming:
//
//	OBS_LIVE=1 go test ./obs -run LiveSwitch
func TestLiveSwitchScene(t *testing.T) {
	if os.Getenv("OBS_LIVE") == "" {
		t.Skip("needs a running OBS: set OBS_LIVE=1")
	}
	c, err := Client()
	if err != nil {
		t.Fatal(err)
	}
	if status, err := c.Stream.GetStreamStatus(); err != nil || status.OutputActive {
		t.Fatalf("OBS is streaming, or can't say (%v)", err)
	}
	before, err := c.Scenes.GetCurrentProgramScene()
	if err != nil {
		t.Fatal(err)
	}
	set := func(name string) {
		if _, err := c.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(name)); err != nil {
			t.Error(err)
		}
	}
	defer set(before.SceneName)
	for _, tc := range []struct{ on, from, to, want string }{
		{GameScene, GameScene, CameraScene, CameraScene},
		{CameraScene, CameraScene, GameScene, GameScene},
		{ReplayScene, CameraScene, GameScene, ReplayScene},
	} {
		set(tc.on)
		if err := SwitchScene(tc.from, tc.to); err != nil {
			t.Fatal(err)
		}
		if now, err := c.Scenes.GetCurrentProgramScene(); err != nil || now.SceneName != tc.want {
			t.Errorf("from %q, SwitchScene(%q, %q) left %+v, want %q", tc.on, tc.from, tc.to, now, tc.want)
		}
	}
}

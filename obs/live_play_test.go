package obs

import (
	"os"
	"testing"
	"time"
)

// TestLivePlayClips plays a clip on program through the stinger, then
// switches back: only run it off air.
//
//	OBS_LIVE_PLAY=1 CLIP=clip.mp4 go test ./obs -run LivePlay
func TestLivePlayClips(t *testing.T) {
	if os.Getenv("OBS_LIVE_PLAY") == "" {
		t.Skip("puts a replay on air: set OBS_LIVE_PLAY=1")
	}
	c, err := Client()
	if err != nil {
		t.Fatal(err)
	}
	if s, err := c.Stream.GetStreamStatus(); err != nil || s.OutputActive {
		t.Fatalf("OBS is streaming (or can't say: %v): not playing a test replay", err)
	}
	before, err := c.Scenes.GetCurrentProgramScene()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	done := make(chan struct{})
	go func() { // what's on program, as it goes
		for {
			select {
			case <-done:
				return
			case <-time.After(500 * time.Millisecond):
				if s, err := c.Scenes.GetCurrentProgramScene(); err == nil {
					t.Logf("%4.1fs %s", time.Since(start).Seconds(), s.SceneName)
				}
			}
		}
	}()
	defer close(done)
	clips := []Clip{{File: os.Getenv("CLIP"), Caption: "GAME 3 · SHARP TAKES A STOCK", Last: 6 * time.Second}}
	if err := PlayClips(ReplayScene, ReplayMedia, clips); err != nil {
		t.Fatal(err)
	}
	t.Logf("played in %s", time.Since(start).Round(100*time.Millisecond))
	transition, _ := c.Transitions.GetCurrentSceneTransition()
	if transition.TransitionName == Stinger {
		t.Errorf("the stinger is still the transition after")
	}
	after, _ := c.Scenes.GetCurrentProgramScene()
	if after.SceneName != before.SceneName {
		t.Errorf("program is %q after, want %q back", after.SceneName, before.SceneName)
	}
}

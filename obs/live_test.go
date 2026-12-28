package obs

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/andreykaipov/goobs/api/requests/mediainputs"
	"github.com/andreykaipov/goobs/api/requests/sources"
)

// TestLiveReplayScene loads a clip into the replay scene of a running OBS
// and saves a screenshot of the scene, without putting it on program:
//
//	OBS_LIVE=1 CLIP=clip.mp4 SHOT=shot.png go test ./obs -run Live
func TestLiveReplayScene(t *testing.T) {
	if os.Getenv("OBS_LIVE") == "" {
		t.Skip("needs a running OBS: set OBS_LIVE=1")
	}
	clip := Clip{File: os.Getenv("CLIP"), Caption: "GAME 3 · SHARP TAKES A STOCK", Last: 9 * time.Second}
	if err := load(ReplayMedia, clip); err != nil {
		t.Fatal(err)
	}
	c, _ := Client()
	time.Sleep(time.Second)
	status, err := c.MediaInputs.GetMediaInputStatus(mediainputs.NewGetMediaInputStatusParams().WithInputName(ReplayMedia))
	if err != nil {
		t.Fatal(err)
	}
	if from := status.MediaDuration - 9000; status.MediaCursor < from {
		t.Errorf("cursor at %.0f ms, want from %.0f: 9 s before the end", status.MediaCursor, from)
	}
	shot, err := c.Sources.GetSourceScreenshot(sources.NewGetSourceScreenshotParams().WithSourceName(ReplayScene).WithImageFormat("png").WithImageWidth(1920))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := base64.StdEncoding.DecodeString(shot.ImageData[strings.Index(shot.ImageData, ",")+1:])
	if path := os.Getenv("SHOT"); path != "" {
		os.WriteFile(path, data, 0o644)
	}
	c.MediaInputs.TriggerMediaInputAction(mediainputs.NewTriggerMediaInputActionParams().WithInputName(ReplayMedia).WithMediaAction("OBS_WEBSOCKET_MEDIA_INPUT_ACTION_STOP"))
}

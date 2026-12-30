package stream

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/AaronLieb/octagon/characters"
	"github.com/AaronLieb/octagon/hud"
	"github.com/AaronLieb/octagon/watcher"
	"github.com/urfave/cli/v3"
)

func TestCommand() *cli.Command {
	return &cli.Command{
		Name:      "test",
		Usage:     "Run the watcher on a recording and print what it sees",
		UsageText: "octagon stream test [--start 1:20:00] [--fps 5] [--save-reads FILE] VIDEO\n   octagon stream test --replay FILE",
		Description: `Reads a recording of the game feed, such as a VOD downloaded with yt-dlp,
as the watcher would read OBS, and prints each game's events with the time
in the video. Nothing is reported. Needs ffmpeg.`,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "start", Aliases: []string{"s"}, Usage: "where to start in the video, like 1:20:00"},
			&cli.StringFlag{Name: "end", Aliases: []string{"e"}, Usage: "where to stop, like 1:40:00"},
			&cli.FloatFlag{Name: "fps", Aliases: []string{"f"}, Value: 5, Usage: "frames read a second"},
			&cli.IntFlag{Name: "width", Aliases: []string{"w"}, Value: 960, Usage: "width frames are scaled to, as OBS screenshots would be"},
			&cli.DurationFlag{Name: "timer", Value: 7 * time.Minute, Usage: "the game clock of the ruleset: when it runs out, more stocks wins, then lower percent (0: leave timeouts to a TO)"},
			&cli.BoolFlag{Name: "reads", Aliases: []string{"r"}, Usage: "print every frame's read too"},
			&cli.StringFlag{Name: "save-reads", Usage: "save every frame's read to a file, to replay with --replay in seconds (the test fixtures in cmd/stream/testdata)"},
			&cli.BoolFlag{Name: "replay", Usage: "replay reads saved with --save-reads instead of reading a video"},
			&cli.StringFlag{Name: "truth", Aliases: []string{"t"}, Usage: "score KO percents against a file of them checked by hand, like tools/hud/truth/ult32.csv"},
		},
		Action: test,
	}
}

func test(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errors.New("give one video to read, or with --replay one recording")
	}
	run := testRun{out: os.Stdout, reads: cmd.Bool("reads"), timer: cmd.Duration("timer")}
	if path := cmd.String("truth"); path != "" {
		truth, err := readTruth(path)
		if err != nil {
			return err
		}
		run.score = &koScore{truth: truth}
	}
	if cmd.Bool("replay") {
		rec, err := loadRecording(cmd.Args().First())
		if err != nil {
			return err
		}
		run.replay(rec)
	} else {
		rec, err := readVideo(ctx, cmd, &run)
		if err != nil {
			return err
		}
		if path := cmd.String("save-reads"); path != "" {
			if err := saveRecording(path, rec); err != nil {
				return err
			}
		}
	}
	run.finish()
	return nil
}

// readVideo reads a video's frames with ffmpeg, giving each frame's read to
// the run as it goes, and returns the reads.
func readVideo(ctx context.Context, cmd *cli.Command, run *testRun) (hud.Recording, error) {
	start, err := clock(cmd.String("start"))
	if err != nil {
		return hud.Recording{}, err
	}
	end, err := clock(cmd.String("end"))
	if err != nil {
		return hud.Recording{}, err
	}
	reader, err := hud.NewReader()
	if err != nil {
		return hud.Recording{}, err
	}
	rec := hud.Recording{Start: start, FPS: cmd.Float("fps")}
	width := int(cmd.Int("width"))
	height := width * 9 / 16

	args := []string{"-loglevel", "error"}
	if start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(start.Seconds(), 'f', 1, 64))
	}
	args = append(args, "-i", cmd.Args().First())
	if end > 0 {
		args = append(args, "-t", strconv.FormatFloat((end-start).Seconds(), 'f', 1, 64))
	}
	args = append(args, "-vf", fmt.Sprintf("fps=%g,scale=%d:%d", rec.FPS, width, height), "-f", "rawvideo", "-pix_fmt", "rgba", "-")
	ff := exec.CommandContext(ctx, "ffmpeg", args...)
	out, err := ff.StdoutPipe()
	if err != nil {
		return rec, err
	}
	if err := ff.Start(); err != nil {
		return rec, fmt.Errorf("run ffmpeg (is it installed?): %w", err)
	}
	defer func() { _ = ff.Wait() }() // ffmpeg ends with the video; its exit says nothing more

	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	for n := 0; ; n++ {
		if _, err := io.ReadFull(out, frame.Pix); err != nil {
			break
		}
		r := reader.Read(frame)
		rec.Reads = append(rec.Reads, r)
		run.add(rec.At(n), r)
	}
	return rec, nil
}

func loadRecording(path string) (hud.Recording, error) {
	f, err := os.Open(path)
	if err != nil {
		return hud.Recording{}, fmt.Errorf("open the reads: %w", err)
	}
	defer f.Close()
	return hud.ReadRecording(f)
}

func saveRecording(path string, rec hud.Recording) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("save the reads: %w", err)
	}
	if err := hud.WriteRecording(f, rec); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// A testRun runs the watcher's tracker over a video's reads, printing what
// it sees, as octagon stream test does.
type testRun struct {
	out     io.Writer
	reads   bool          // print every frame's read
	timer   time.Duration // the tracker's Timer
	score   *koScore      // nil without a truth file
	tracker *watcher.Tracker
}

// base is when a video starts, for the tracker's clock.
var base = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// add gives the tracker a frame's read, at a time in the video.
func (t *testRun) add(at time.Duration, r hud.Reading) {
	if t.tracker == nil {
		t.tracker = &watcher.Tracker{Timer: t.timer}
	}
	if t.reads {
		fmt.Fprintf(t.out, "%s  %v\n", stamp(at), r)
	}
	for _, e := range t.tracker.Add(base.Add(at), r) {
		fmt.Fprintf(t.out, "%s  %s\n", stamp(e.At.Sub(base)), describe(e))
		if t.score != nil {
			t.score.add(e.At.Sub(base), e)
		}
	}
}

// replay gives the tracker every frame of a recording.
func (t *testRun) replay(rec hud.Recording) {
	for n, r := range rec.Reads {
		t.add(rec.At(n), r)
	}
}

// finish prints the KO percents' score, with a truth file.
func (t *testRun) finish() {
	if t.score != nil {
		t.score.report(t.out)
	}
}

func describe(e watcher.Event) string {
	side := [2]string{"left", "right"}[e.Side]
	switch e.Kind {
	case watcher.GameStarted:
		names := [2]string{"?", "?"}
		for i, id := range e.Characters {
			if name, ok := characters.Name(id); ok {
				names[i] = name
			}
		}
		return fmt.Sprintf("game started, %d stocks each: %s vs %s", e.Stocks, names[0], names[1])
	case watcher.StockLost:
		if str := e.String; str.On {
			estimated := ""
			if str.Estimated {
				estimated = " (estimated)"
			}
			return fmt.Sprintf("%s lost a stock, %d left: %d%% to %d%%%s in %.1f s, KO %.0f s before", side, e.Stocks,
				str.From, str.To, estimated, str.Last.Sub(str.Start).Seconds(), e.At.Sub(str.KO).Seconds())
		}
		return fmt.Sprintf("%s lost a stock, %d left", side, e.Stocks)
	case watcher.Spike:
		return fmt.Sprintf("%s took %d%% to %d%%", side, e.From, e.To)
	case watcher.GameWon, watcher.Unclear:
		if e.ButtonCheck {
			return "BUTTON CHECK (dropped before a set's first game), else " + describe(watcher.Event{Kind: e.Kind, Side: e.Side, Stocks: e.Stocks, Reason: e.Reason, OnTime: e.OnTime})
		}
	}
	switch e.Kind {
	case watcher.GameWon:
		if e.OnTime {
			return fmt.Sprintf("GAME: %s won %s", side, e.Reason)
		}
		return fmt.Sprintf("GAME: %s won, %d stocks left", side, e.Stocks)
	case watcher.Unclear:
		return "UNCLEAR: " + e.Reason
	}
	return "?"
}

// clock reads a time in a video, like 1:20:00, 20:00 or 90.
func clock(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	var total float64
	for _, part := range splitColons(s) {
		f, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, fmt.Errorf("can't read %q as a time like 1:20:00", s)
		}
		total = total*60 + f
	}
	return time.Duration(total * float64(time.Second)), nil
}

func splitColons(s string) []string {
	var parts []string
	last := 0
	for i, c := range s {
		if c == ':' {
			parts = append(parts, s[last:i])
			last = i + 1
		}
	}
	return append(parts, s[last:])
}

func stamp(d time.Duration) string {
	s := int(d.Seconds())
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}

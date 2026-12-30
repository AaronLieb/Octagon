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
		UsageText: "octagon stream test [--start 1:20:00] [--fps 5] VIDEO",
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
			&cli.StringFlag{Name: "truth", Aliases: []string{"t"}, Usage: "score KO percents against a file of them checked by hand, like tools/hud/truth/ult32.csv"},
		},
		Action: test,
	}
}

func test(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errors.New("give one video to read")
	}
	start, err := clock(cmd.String("start"))
	if err != nil {
		return err
	}
	var score *koScore
	if path := cmd.String("truth"); path != "" {
		truth, err := readTruth(path)
		if err != nil {
			return err
		}
		score = &koScore{truth: truth}
	}
	end, err := clock(cmd.String("end"))
	if err != nil {
		return err
	}
	reader, err := hud.NewReader()
	if err != nil {
		return err
	}
	fps := cmd.Float("fps")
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
	args = append(args, "-vf", fmt.Sprintf("fps=%g,scale=%d:%d", fps, width, height), "-f", "rawvideo", "-pix_fmt", "rgba", "-")
	ff := exec.CommandContext(ctx, "ffmpeg", args...)
	out, err := ff.StdoutPipe()
	if err != nil {
		return err
	}
	if err := ff.Start(); err != nil {
		return fmt.Errorf("run ffmpeg (is it installed?): %w", err)
	}
	defer func() { _ = ff.Wait() }() // ffmpeg ends with the video; its exit says nothing more

	tracker := watcher.Tracker{Timer: cmd.Duration("timer")}
	base := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	for n := 0; ; n++ {
		if _, err := io.ReadFull(out, frame.Pix); err != nil {
			break
		}
		at := base.Add(start + time.Duration(float64(n)/fps*float64(time.Second)))
		r := reader.Read(frame)
		if cmd.Bool("reads") {
			fmt.Printf("%s  %v\n", stamp(at.Sub(base)), r)
		}
		for _, e := range tracker.Add(at, r) {
			fmt.Printf("%s  %s\n", stamp(e.At.Sub(base)), describe(e))
			if score != nil {
				score.add(e.At.Sub(base), e)
			}
		}
	}
	if score != nil {
		score.report(os.Stdout)
	}
	return nil
}

// describe says what an event is, for a TO.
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

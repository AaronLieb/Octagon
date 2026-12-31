package stream

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/AaronLieb/octagon/hud"
	"github.com/AaronLieb/octagon/obs"
	"github.com/AaronLieb/octagon/watcher"
	"github.com/charmbracelet/log"
	"github.com/urfave/cli/v3"
)

func WatchCommand() *cli.Command {
	return &cli.Command{
		Name:      "watch",
		Usage:     "Watch the game in OBS and report the stream's sets",
		UsageText: "octagon stream watch --source \"Game Capture\" [--stream name] [--local] [--no-replays] [--no-camera]",
		Description: `Reads each player's percent and stocks from the game source in OBS, and
reports each game of the set on the stream to start.gg as it ends, then the
set. A game is won on a last KO, or when the clock runs out (--timer), by
whoever has more stocks, then the lower percent: sudden death doesn't count.
A game that ends any other way (a quit, a disconnect, a timeout after a
pause) is left for a TO: the stream page says so.

The set reported is the one in progress on the stream, or else the next in
its queue on start.gg. Each game is saved with the stocks each player had
left, and the characters the VS screen named (a Mii is taken to be a Mii
Brawler, and Roy to be Fire Emblem's, not Bowser Jr.'s costume). A set is
reported once someone has won 3 games; one played as a best
of 3 is finished from the stream page, which also shows which player is on
the left of the screen, with a button to swap them.

A clip is saved from OBS's replay buffer at each stock lost and each fast
rise in percent, and when the set is reported they play on the Replays
scene that octagon stream setup makes, under a big REPLAY plate, before
switching back. Without that scene, or with --no-replays, no clips are saved.

About 5 seconds after a game that doesn't end the set, OBS goes from the game
scene (--game-scene) to the players' camera (--camera-scene), and back as the
next game starts. It switches only between those two: on any other scene, OBS
is left alone. After a game the watcher can't call, it stays on the game.
--no-camera turns this off.

Needs OBS's WebSocket server (OBS_WS_ADDR, OBS_WS_PASS) and the Octagon API
(OCTAGON_API, like https://user:password@octagon.beer; default
http://localhost:8080). With --local it reports to the Octagon API running on
this computer (./start-dev.sh, on PORT or 8080) whatever OCTAGON_API says.`,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "source", Aliases: []string{"g"}, Usage: "the OBS source showing the game, with nothing over it", Required: true},
			&cli.StringFlag{Name: "tournament", Aliases: []string{"t"}, Value: "octagon", Usage: "tournament short slug"},
			&cli.StringFlag{Name: "stream", Aliases: []string{"s"}, Usage: "the start.gg stream to report the sets of (default: the only one)"},
			&cli.StringFlag{Name: "replay-scene", Value: obs.ReplayScene, Usage: "OBS scene to play replays on"},
			&cli.StringFlag{Name: "replay-media", Value: obs.ReplayMedia, Usage: "media source on the replay scene to play them in"},
			&cli.BoolFlag{Name: "no-replays", Usage: "save and play no clips"},
			&cli.StringFlag{Name: "game-scene", Value: obs.GameScene, Usage: "OBS scene showing the game"},
			&cli.StringFlag{Name: "camera-scene", Value: obs.CameraScene, Usage: "OBS scene showing the players, for between games"},
			&cli.BoolFlag{Name: "no-camera", Usage: "don't switch to the players between games"},
			&cli.FloatFlag{Name: "fps", Aliases: []string{"f"}, Value: 5, Usage: "screenshots a second"},
			&cli.IntFlag{Name: "width", Aliases: []string{"w"}, Value: 960, Usage: "width screenshots are taken at"},
			&cli.DurationFlag{Name: "timer", Value: 7 * time.Minute, Usage: "the game clock of the ruleset: when it runs out, more stocks wins, then lower percent (0: leave timeouts to a TO)"},
			&cli.BoolFlag{Name: "local", Aliases: []string{"l"}, Usage: "report to the Octagon API on this computer, not OCTAGON_API's"},
			&cli.BoolFlag{Name: "dry-run", Aliases: []string{"n"}, Usage: "say what would be reported, without reporting it"},
		},
		Action: watch,
	}
}

func watch(ctx context.Context, cmd *cli.Command) error {
	source := cmd.String("source")
	width := int(cmd.Int("width"))
	scene, media := cmd.String("replay-scene"), cmd.String("replay-media")

	reader, err := hud.NewReader()
	if err != nil {
		return err
	}
	if _, err := obs.Screenshot(source, width); err != nil {
		return fmt.Errorf("%w\nIs %q the name of the game's source in OBS?", err, source)
	}
	var clipper watcher.Clipper
	if !cmd.Bool("no-replays") {
		switch ok, err := obs.HasScene(scene); {
		case err != nil:
			return err
		case !ok:
			log.Warn("No replays: OBS has no replay scene. Run octagon stream setup to make it, or pass --no-replays", "scene", scene)
		default:
			if _, err := obs.SaveReplay(); errors.Is(err, obs.ErrNoReplayBuffer) {
				return err
			}
			clipper = clips{scene, media}
		}
	}

	var switcher watcher.Scenes
	if !cmd.Bool("no-camera") {
		switcher, err = pickScenes(cmd.String("game-scene"), cmd.String("camera-scene"), obs.HasScene)
		if err != nil {
			return err
		}
	}

	base := apiBase(cmd.Bool("local"))
	client, err := watcher.NewClient(base, cmd.String("tournament"))
	if err != nil {
		return err
	}
	stream, err := pickStream(ctx, client, cmd.String("stream"))
	if err != nil {
		return err
	}
	client.SetStream(stream.ID)
	var api watcher.Octagon = client
	if cmd.Bool("dry-run") {
		api = newDryRun(client)
	}

	log.Info("Watching", "source", source, "tournament", cmd.String("tournament"), "stream", stream.Name, "replays", scene != "")
	session := watcher.NewSession(api, clipper, stream.ID)
	session.UseScenes(switcher)
	tracker := watcher.Tracker{Timer: cmd.Duration("timer")}
	every := time.Duration(float64(time.Second) / cmd.Float("fps"))
	tick := time.NewTicker(every)
	defer tick.Stop()
	var failing time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-tick.C:
			img, err := obs.Screenshot(source, width)
			if err != nil {
				if failing.IsZero() || now.Sub(failing) > time.Minute {
					log.Warn("Can't take a screenshot of the game", "source", source, "err", err)
					failing = now
				}
				session.Tick(ctx, now)
				continue
			}
			failing = time.Time{}
			events := tracker.Add(now, reader.Read(img))
			for _, e := range events {
				if e.Kind != watcher.Spike || log.GetLevel() <= log.DebugLevel {
					log.Info(describe(e))
				}
			}
			session.Handle(ctx, events)
			session.Seen(now, tracker.Percents())
			session.Tick(ctx, now)
		}
	}
}

func pickStream(ctx context.Context, c *watcher.Client, name string) (watcher.Stream, error) {
	streams, err := c.Streams(ctx)
	if err != nil {
		return watcher.Stream{}, err
	}
	var names []string
	for _, s := range streams {
		if name == "" && len(streams) == 1 || strings.EqualFold(s.Name, name) {
			return s, nil
		}
		names = append(names, s.Name)
	}
	if len(streams) == 0 {
		return watcher.Stream{}, errors.New("the tournament has no streams on start.gg: add one in its settings, under Streams")
	}
	if name == "" {
		return watcher.Stream{}, fmt.Errorf("the tournament has %d streams: pick one with --stream (%s)", len(streams), strings.Join(names, ", "))
	}
	return watcher.Stream{}, fmt.Errorf("the tournament has no stream called %q: it has %s", name, strings.Join(names, ", "))
}

type clips struct{ scene, media string }

func (c clips) Save() (string, error) { return obs.SaveReplay() }

// Delete deletes a clip's file, which OBS saved on this computer.
func (c clips) Delete(file string) error {
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
func (c clips) Play(clips []watcher.Clip) error {
	out := make([]obs.Clip, len(clips))
	for i, clip := range clips {
		out[i] = obs.Clip{File: clip.File, Last: clip.Last, Cut: clip.Cut}
	}
	return obs.PlayClips(c.scene, c.media, out)
}

// dryRun answers with what it would have saved: otherwise the watcher would
// take start.gg's games for a TO's and start each game afresh.
type dryRun struct {
	watcher.Octagon
	saved map[int][]watcher.Game // by set
}

func newDryRun(api watcher.Octagon) *dryRun {
	return &dryRun{Octagon: api, saved: map[int][]watcher.Game{}}
}

func (d *dryRun) Progress(ctx context.Context, set watcher.Set) ([]watcher.Game, error) {
	if games, ok := d.saved[set.ID]; ok {
		return slices.Clone(games), nil
	}
	return d.Octagon.Progress(ctx, set)
}

func (d *dryRun) Save(_ context.Context, set watcher.Set, games []watcher.Game, final bool) error {
	d.saved[set.ID] = slices.Clone(games)
	what := "save the games so far"
	if final {
		what = "report the set"
	}
	var played []string
	for _, g := range games {
		played = append(played, fmt.Sprintf("%d (%d-%d stocks)", g.Winner, g.Stocks[0], g.Stocks[1]))
	}
	log.Info("Would "+what, "set", set.ID, "players", set.Player1+" vs "+set.Player2, "winners", strings.Join(played, ", "))
	return nil
}

func apiBase(local bool) string {
	if base := os.Getenv("OCTAGON_API"); base != "" && !local {
		return base
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return "http://localhost:" + port
}

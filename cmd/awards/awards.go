// Package awards is the `octagon awards` command: statistics over many
// Octagons, for an awards ceremony.
package awards

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/AaronLieb/octagon/awards"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/urfave/cli/v3"
)

const (
	defaultFirst = 101
	defaultLast  = 199
)

func rangeFlags() []cli.Flag {
	return []cli.Flag{
		&cli.IntFlag{Name: "first", Aliases: []string{"f"}, Usage: "The first Octagon", Value: defaultFirst},
		&cli.IntFlag{Name: "last", Aliases: []string{"l"}, Usage: "The last Octagon", Value: defaultLast},
	}
}

func Command() *cli.Command {
	return &cli.Command{
		Name:  "awards",
		Usage: "Statistics over many Octagons, for an awards ceremony",
		Description: `First download the brackets, then report on them. Downloading
skips Octagons saved before and ones that haven't finished, so run it
again later to fetch only the new ones. Downloads are saved in
` + config.GetConfigPath() + awards.Dir,
		Commands: []*cli.Command{downloadCommand(), reportCommand()},
	}
}

func downloadCommand() *cli.Command {
	return &cli.Command{
		Name:  "download",
		Usage: "Save the singles and redemption brackets of each Octagon from start.gg",
		Flags: append(rangeFlags(),
			&cli.BoolFlag{Name: "refresh", Aliases: []string{"r"}, Usage: "Download Octagons again even if they were saved before"},
			&cli.DurationFlag{Name: "delay", Aliases: []string{"d"}, Usage: "The least time between requests to start.gg", Value: time.Second},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if _, err := startgg.GetClient(ctx); err != nil {
				return err
			}
			d := awards.Downloader{Delay: cmd.Duration("delay"), RateLimitWait: time.Minute, Refresh: cmd.Bool("refresh")}
			return d.Download(ctx, cmd.Int("first"), cmd.Int("last"))
		},
	}
}

func reportCommand() *cli.Command {
	return &cli.Command{
		Name:  "report",
		Usage: "Work out the awards from the downloaded Octagons",
		Flags: append(rangeFlags(),
			&cli.IntFlag{Name: "top", Aliases: []string{"t"}, Usage: "How many players to list for each award", Value: 10},
			&cli.IntFlag{Name: "rivalries", Usage: "How many rivalries to list", Value: 3},
			&cli.IntFlag{Name: "popular", Usage: "How many popular characters to list", Value: 10},
			&cli.IntFlag{Name: "min-comeback-sets", Usage: "Sets started LL (best-of-5) or L (best-of-3) needed for the comeback award", Value: awards.DefaultOptions.MinComebackSets},
			&cli.IntFlag{Name: "min-timed-sets", Usage: "Timed best-of-5 sets needed for the longest sets award", Value: awards.DefaultOptions.MinTimedSets},
			&cli.IntFlag{Name: "min-deciders", Usage: "Deciding games needed for the clutch award", Value: awards.DefaultOptions.MinDeciders},
			&cli.IntFlag{Name: "min-attended", Aliases: []string{"m"}, Usage: "Octagons needed for every award but attendance", Value: awards.DefaultOptions.MinAttended},
			&cli.IntFlag{Name: "min-bo5", Usage: "Best-of-5 sets needed for the game 5 award", Value: awards.DefaultOptions.MinBo5Sets},
			&cli.FloatFlag{Name: "max-rival-winrate", Usage: "The most sets either player of a rivalry may have won", Value: awards.DefaultOptions.MaxRivalWinRate},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			first, last := cmd.Int("first"), cmd.Int("last")
			tournaments, err := awards.LoadRange(first, last)
			if err != nil {
				return err
			}
			if len(tournaments) == 0 {
				return fmt.Errorf("no Octagons from #%d to #%d are downloaded: run `octagon awards download` first", first, last)
			}
			opts := awards.DefaultOptions
			opts.MinAttended = cmd.Int("min-attended")
			opts.MinBo5Sets = cmd.Int("min-bo5")
			opts.MaxRivalWinRate = cmd.Float("max-rival-winrate")
			opts.MinDeciders = cmd.Int("min-deciders")
			opts.MinTimedSets = cmd.Int("min-timed-sets")
			opts.MinComebackSets = cmd.Int("min-comeback-sets")
			opts.Resolve = func(id string) string { return startgg.ToString(config.ResolveAlias(startgg.ToID(id))) }
			awards.Compute(tournaments, opts).Write(os.Stdout, awards.Report{
				Top: cmd.Int("top"), Rivalries: cmd.Int("rivalries"), Popular: cmd.Int("popular"), Reps: 3, First: first, Last: last,
			})
			return nil
		},
	}
}

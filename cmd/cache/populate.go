package cache

import (
	"context"
	"fmt"

	"github.com/AaronLieb/octagon/players"
	"github.com/urfave/cli/v3"
)

func PopulateCommand() *cli.Command {
	return &cli.Command{
		Name:    "populate",
		Usage:   "Save who entered past Octagons, and every tag they entered under",
		Aliases: []string{"p"},
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:  "history",
				Usage: "How many Octagons back to read, up to the current one (0 reads them all)",
				Value: 0,
			},
		},
		Action: populate,
	}
}

func populate(ctx context.Context, cmd *cli.Command) error {
	latest, err := players.Latest(ctx)
	if err != nil {
		return fmt.Errorf("couldn't find the current Octagon: %w", err)
	}
	from := 1
	if h := int(cmd.Int("history")); h > 0 {
		from = max(latest-h+1, 1)
	}
	fmt.Printf("Reading Octagons #%d to #%d, one a second...\n", from, latest)
	recorded, err := players.Sync(ctx, from, latest)
	if err != nil {
		return err
	}
	fmt.Printf("Saved the players of %d Octagons\n", recorded)
	return nil
}

package cache

import (
	"context"
	"fmt"
	"strings"

	"github.com/AaronLieb/octagon/players"
	"github.com/urfave/cli/v3"
)

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "List players who have entered an Octagon",
		Aliases: []string{"l", "ls"},
		Action:  listPlayers,
	}
}

func listPlayers(ctx context.Context, cmd *cli.Command) error {
	all, err := players.All()
	if err != nil {
		return err
	}
	if len(all) == 0 {
		fmt.Println("No players saved yet: run 'octagon cache populate'")
		return nil
	}

	fmt.Printf("%d players, the most Octagons first:\n\n", len(all))
	for _, p := range all {
		aliases := ""
		if len(p.Aliases) > 0 {
			aliases = "formerly " + strings.Join(p.Aliases, ", ")
		}
		fmt.Printf("%-25s %-9s %4d  %s\n", p.Tag, p.ID, len(p.Octagons), aliases)
	}
	return nil
}

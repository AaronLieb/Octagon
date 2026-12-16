// Package rating is responsible for fetching and manipulating SchuStats ratings
package rating

import (
	"context"
	"fmt"

	"github.com/AaronLieb/octagon/ratings"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
	"github.com/urfave/cli/v3"
)

const desc = `Will fetch player ratings from an external rating database.
Currently, this command will not function without credentials to a
firebase realtime database containing player ratings.`

func Command() *cli.Command {
	return &cli.Command{
		Name:        "rating",
		Usage:       "Fetch a player's rating",
		Description: desc,
		UsageText:   "octagon rating [playerId]",
		Action:      GetRating,
		Commands: []*cli.Command{
			biasCommand(),
		},
	}
}

func GetRating(ctx context.Context, cmd *cli.Command) error {
	log.Debug("Rating")

	if cmd.Args().Len() < 1 {
		return fmt.Errorf("please provide a userid or player name")
	}
	userInput := cmd.Args().First()

	playerID, err := resolvePlayerInput(userInput)
	if err != nil {
		return fmt.Errorf("could not resolve '%s': %w", userInput, err)
	}

	rating, err := ratings.Get(ctx, startgg.ToID(playerID))
	if err != nil {
		return err
	}
	fmt.Println(rating)
	return nil
}

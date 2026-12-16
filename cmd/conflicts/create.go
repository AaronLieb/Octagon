package conflicts

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/cmd/internal/cliutil"
	"github.com/AaronLieb/octagon/conflicts"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/urfave/cli/v3"
)

func createCommand() *cli.Command {
	return &cli.Command{
		Name:    "create",
		Usage:   "creates a conflict: octagon conflict create player1name player2name",
		Aliases: []string{"c", "add", "a"},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "expires",
				Aliases: []string{"e"},
				Usage:   "Expiration duration (e.g., '24h', '7d', '2w')",
			},
			&cli.IntFlag{
				Name:    "priority",
				Aliases: []string{"p"},
				Usage:   "Priority level (1-3 for conflicts, -1 to -3 for set requests)",
				Value:   3,
			},
			&cli.StringFlag{
				Name:    "reason",
				Aliases: []string{"r"},
				Usage:   "Reason for the conflict",
			},
			&cli.StringFlag{
				Name:  "round",
				Usage: "Specific round (e.g., 'WR1' for winners round 1, 'LR2' for losers round 2)",
			},
		},
		Action: createConflict,
	}
}

func createConflict(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args().Slice()
	if len(args) < 2 {
		return fmt.Errorf("usage: octagon conflict create player1name player2name")
	}

	player1Name := args[0]
	player2Name := args[1]
	reason := cmd.String("reason")

	// Validate priority
	priority := cmd.Int("priority")

	label := "conflict"
	if priority < 0 {
		label = "set request"
	}

	// Parse round if provided
	var round *brackets.Round
	if roundStr := cmd.String("round"); roundStr != "" {
		r, err := brackets.ParseRound(roundStr)
		if err != nil {
			return err
		}
		round = &r
	}

	// Parse expiration if provided
	var expiration *time.Time
	if expiresStr := cmd.String("expires"); expiresStr != "" {
		duration, err := cliutil.ParseDuration(expiresStr)
		if err != nil {
			return fmt.Errorf("invalid expiration format: %v", err)
		}
		exp := time.Now().Add(duration)
		expiration = &exp
	}

	// Find player IDs
	player1, err := cache.FindPlayer(player1Name)
	if err != nil {
		return fmt.Errorf("could not find player '%s': %v", player1Name, err)
	}

	player2, err := cache.FindPlayer(player2Name)
	if err != nil {
		return fmt.Errorf("could not find player '%s': %v", player2Name, err)
	}

	// Confirm players
	fmt.Printf("Create %s between:\n", label)
	fmt.Printf("  Player 1: %s (ID: %s)\n", player1.Name, startgg.ToString(player1.ID))
	fmt.Printf("  Player 2: %s (ID: %s)\n", player2.Name, startgg.ToString(player2.ID))
	fmt.Printf("  Priority: %d\n", priority)
	if round != nil {
		fmt.Printf("  Round: %s\n", round)
	}
	if reason != "" {
		fmt.Printf("  Reason: %s\n", reason)
	}

	ok, err := cliutil.Confirm(os.Stdin, os.Stdout, "Confirm?")
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("Cancelled")
		return nil
	}

	// Create and save conflict
	newConflict := conflicts.Conflict{
		Priority:   int(priority),
		Reason:     reason,
		Expiration: expiration,
		Round:      round,
		Players: []conflicts.Player{
			{Name: player1.Name, ID: player1.ID},
			{Name: player2.Name, ID: player2.ID},
		},
	}

	err = conflicts.SaveConflict(newConflict)
	if err != nil {
		return fmt.Errorf("failed to save conflict: %v", err)
	}

	fmt.Printf("%s created successfully\n", label)
	return nil
}

package rating

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/cmd/internal/cliutil"
	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/urfave/cli/v3"
)

func biasCommand() *cli.Command {
	return &cli.Command{
		Name:  "bias",
		Usage: "Manage rating biases",
		Commands: []*cli.Command{
			addBiasCommand(),
			listBiasCommand(),
		},
	}
}

func addBiasCommand() *cli.Command {
	return &cli.Command{
		Name:  "add",
		Usage: "Add a rating bias, in placement groups: octagon rating bias add player spr reason (+1 seeds them a group better, like 9th to 7th; -1 a group worse)",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "expires",
				Aliases: []string{"e"},
				Usage:   "Expiration duration (e.g., '24h', '7d', '2w')",
			},
		},
		Action: addBias,
	}
}

func listBiasCommand() *cli.Command {
	return &cli.Command{
		Name:   "list",
		Usage:  "List all rating biases",
		Action: listBiases,
	}
}

func addBias(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args().Slice()
	if len(args) < 3 {
		return fmt.Errorf("usage: octagon rating bias add player spr reason")
	}

	playerInput := args[0]
	sprStr := strings.TrimPrefix(args[1], "+")
	reason := strings.Join(args[2:], " ")

	// Try to find player by name, fall back to ID
	playerID, err := resolvePlayerInput(playerInput)
	if err != nil {
		return fmt.Errorf("could not resolve player '%s': %v", playerInput, err)
	}

	spr, err := strconv.ParseFloat(sprStr, 64)
	if err != nil {
		return fmt.Errorf("invalid bias %q: give a number of placement groups, like 1, -1 or 0.5", args[1])
	}
	if err := config.CheckBiasSPR(spr); err != nil {
		return err
	}

	var expiration *time.Time
	if expiresStr := cmd.String("expires"); expiresStr != "" {
		duration, err := cliutil.ParseDuration(expiresStr)
		if err != nil {
			return fmt.Errorf("invalid expiration format: %v", err)
		}
		exp := time.Now().Add(duration)
		expiration = &exp
	}

	bias := config.Bias{
		PlayerID:   playerID,
		SPR:        spr,
		Reason:     reason,
		Expiration: expiration,
	}

	err = config.SaveBias(bias)
	if err != nil {
		return fmt.Errorf("failed to save bias: %v", err)
	}

	fmt.Printf("Added bias for player %s: %+g placement groups (%s)\n", playerID, spr, reason)
	if expiration != nil {
		fmt.Printf("Expires: %s\n", expiration.Format("2006-01-02 15:04:05"))
	}

	return nil
}

func resolvePlayerInput(input string) (string, error) {
	// Try to find player by name first
	player, err := cache.FindPlayer(input)
	if err == nil {
		return startgg.ToString(player.ID), nil
	}

	// Fall back to treating input as ID
	if _, err := strconv.Atoi(input); err == nil {
		return input, nil
	}

	return "", fmt.Errorf("not found as player name or valid ID")
}

func listBiases(ctx context.Context, cmd *cli.Command) error {
	biases := config.GetBiases()

	if len(biases) == 0 {
		fmt.Println("No biases found")
		return nil
	}

	fmt.Printf("%-15s %-10s %-20s %s\n", "Player ID", "SPR", "Expires", "Reason")
	fmt.Println(strings.Repeat("-", 70))

	for _, bias := range biases {
		expiresStr := "Never"
		if bias.Expiration != nil {
			expiresStr = bias.Expiration.Local().Format("2006-01-02 15:04")
		}

		fmt.Printf("%-15s %-10s %-20s %s\n",
			bias.PlayerID, fmt.Sprintf("%+g", bias.SPR), expiresStr, bias.Reason)
	}

	return nil
}

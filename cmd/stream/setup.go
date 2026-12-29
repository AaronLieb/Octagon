package stream

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/AaronLieb/octagon/config"
	"github.com/AaronLieb/octagon/obs"
	"github.com/urfave/cli/v3"
)

func SetupCommand() *cli.Command {
	return &cli.Command{
		Name:      "setup",
		Usage:     "Make OBS's replay scene and stinger for the watcher's replays",
		UsageText: "octagon stream setup",
		Description: `Makes the "Replays" scene in OBS: a media source that plays each clip full
screen, as the stream showed it, with a big REPLAY plate in the bottom
right, in the stream overlay's style, and a sound that plays as replays
start. Turns on and starts OBS's
replay buffer, which clips are saved from.

Replays go in and out through a stinger, an octagon that covers the screen
and opens onto the next scene. OBS can't add transitions from outside, so add
it once by hand (it says how), then run this again to point it at its file.
Running it again adds only what is missing.

Needs OBS's WebSocket server (OBS_WS_ADDR, OBS_WS_PASS).`,
		Action: setup,
	}
}

func setup(ctx context.Context, cmd *cli.Command) error {
	dir := filepath.Join(config.GetConfigPath(), "obs")
	done, err := obs.SetupReplays(dir)
	if err != nil {
		return err
	}
	for _, r := range done.Removed {
		fmt.Println("Removed", r, "(no longer used)")
	}
	if len(done.Made) == 0 && len(done.Removed) == 0 {
		fmt.Printf("The %q scene was already set up.\n", obs.ReplayScene)
	} else {
		for _, m := range done.Made {
			fmt.Println("Made", m)
		}
	}
	fmt.Println("Replay buffer:", done.ReplayBuffer)
	if done.StingerReady {
		fmt.Printf("The %q transition plays %s.\n", obs.Stinger, done.StingerFile)
		fmt.Println("Ready: octagon stream watch plays each set's replays on it once the set is reported.")
		return nil
	}
	fmt.Printf(`
One thing is left to do by hand, as OBS can't add transitions from outside:
  1. In OBS's Scene Transitions dock, click +, pick Stinger, and name it %q.
  2. In its properties, set Video File to
       %s
     and Transition Point to 450 ms. Leave Audio Fade Style as it is.
  3. Run octagon stream setup again to check it.
Without it, replays come and go with OBS's current transition.
`, obs.Stinger, done.StingerFile)
	return nil
}

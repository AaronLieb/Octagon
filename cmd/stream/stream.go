/*
	Package stream provides commands for the stream watcher, which reads the

game from OBS and reports sets on its own.
*/
package stream

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:      "stream",
		UsageText: "octagon stream [subcommand]",
		Usage:     "Watch the stream and report its sets",
		Commands: []*cli.Command{
			WatchCommand(),
			TestCommand(),
			SetupCommand(),
		},
	}
}

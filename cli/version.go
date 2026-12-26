package cli

import (
	"context"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/roysitumorang/lestari-backend/build"
	"github.com/roysitumorang/lestari-backend/helper"
)

func versionCommand() *cli.Command {
	return &cli.Command{
		Name:    "version",
		Aliases: []string{"v"},
		Usage:   "print version",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			_, _ = os.Stdout.WriteString(helper.Sprintf("Version: %s\nCommit: %s\nBuild: %s\n", build.Version, build.Commit, build.Time))
			return nil
		},
	}
}

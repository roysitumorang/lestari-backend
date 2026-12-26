// Package cli holds the commands of the binary, one file per command.
package cli

import (
	"context"

	"github.com/joho/godotenv"
	"github.com/urfave/cli/v3"

	"github.com/roysitumorang/lestari-backend/build"
	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/helper"
)

// Run runs the command that args names
func Run(ctx context.Context, args []string) error {
	logger := helper.NewLogger()
	// .env is optional: in containers the environment is set directly
	_ = godotenv.Load(".env")
	helper.SetErrorReporter(config.NewErrorReporter(config.Load()))
	cmd := &cli.Command{
		Name:  build.AppName,
		Usage: "Lestari back-office API",
		Commands: []*cli.Command{
			versionCommand(),
			runCommand(logger),
			migrationCommand(),
			seedCommand(logger),
			routesCommand(logger),
		},
	}
	return cmd.Run(ctx, args)
}

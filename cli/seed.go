package cli

import (
	"context"
	"log/slog"

	"github.com/urfave/cli/v3"

	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/router"
	"github.com/roysitumorang/lestari-backend/seeds"
)

func seedCommand() *cli.Command {
	ctxt := "Cli-SeedCommand"
	return &cli.Command{
		Name:  "seed",
		Usage: "migrate, then create the demo store (demo@lestari.id)",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			// it sends its records through the API, so it opens the connections of a server
			service, err := router.MakeHandler(ctx, config.Load(), router.WithoutJobs())
			if err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMakeHandler")
				return err
			}
			defer service.Close()
			if err = service.Migrator.Migrate(ctx); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMigrate")
				return err
			}
			// without the request log: one line per record would bury the result
			info, err := seeds.Demo(ctx, service.NewApp(slog.New(slog.DiscardHandler)), service.SeedDeps())
			if err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrDemo")
				return err
			}
			helper.Log(ctx, slog.LevelInfo, helper.Sprintf("demo store ready: %s / %s (store %s)", info.Email, info.Password, info.StoreID), ctxt, "")
			return nil
		},
	}
}

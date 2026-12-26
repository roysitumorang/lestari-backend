package cli

import (
	"context"
	"errors"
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
		Commands: []*cli.Command{
			seedProductsCommand(),
		},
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

func seedProductsCommand() *cli.Command {
	ctxt := "Cli-SeedProductsCommand"
	return &cli.Command{
		Name:      "products",
		Usage:     "add the products of an .xlsx or .csv file to a store, with their categories and stock",
		ArgsUsage: "FILE",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "email", Usage: "the email of the owner of the store", Required: true},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			filename := cmd.Args().First()
			if filename == "" {
				return errors.New("name the file: lestari seed products --email owner@example.com products.xlsx")
			}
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
			info, err := seeds.Products(ctx, service.SeedDeps(), cmd.String("email"), filename)
			if err != nil {
				helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrProducts")
				return err
			}
			helper.Log(ctx, slog.LevelInfo, helper.Sprintf("%s: %d products and %d categories added, %d products skipped because the store has them", info.StoreName, info.Products, info.Categories, info.Skipped), ctxt, "")
			return nil
		},
	}
}

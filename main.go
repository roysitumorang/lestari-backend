//	@title			Lestari API
//	@version		1.0.0
//	@description	API of the Lestari point of sale: the back office of the owner and the sync of the cashier app. Every response uses the same envelope; lists put a page of rows in data, errors put a code (and field messages) there.

//	@contact.name	Roy Situmorang

//	@BasePath	/api/v1

//	@accept		json
//	@produce	json

//	@schemes	http https

//	@securitydefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				"Bearer <access_token>" from POST /auth/login

// @Security	BearerAuth
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/joho/godotenv"
	"github.com/urfave/cli/v3"

	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/migrations"
	"github.com/roysitumorang/lestari-backend/router"
	"github.com/roysitumorang/lestari-backend/seeds"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	ctxt := "Main"
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := helper.NewLogger()
	// .env is optional: in containers the environment is set directly
	_ = godotenv.Load(".env")
	// connect builds the service graph and applies pending migrations
	connect := func(ctx context.Context) (*router.Service, error) {
		cfg := config.Load()
		service, err := router.MakeHandler(ctx, cfg)
		if err != nil {
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMakeHandler")
			return nil, err
		}
		if err = service.Migrator.Migrate(ctx); err != nil {
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMigrate")
			service.Close()
			return nil, err
		}
		return service, nil
	}
	cmd := &cli.Command{
		Name:  config.AppName,
		Usage: "Lestari back-office API",
		Commands: []*cli.Command{
			{
				Name:    "version",
				Aliases: []string{"v"},
				Usage:   "print version",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					_, _ = os.Stdout.WriteString(helper.Sprintf("Version: %s\nCommit: %s\nBuild: %s\n", config.Version, config.Commit, config.Build))
					return nil
				},
			}, {
				Name:    "run",
				Aliases: []string{"serve"},
				Usage:   "migrate, then serve the API",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					cfg := config.Load()
					if err := cfg.Validate(); err != nil {
						return err
					}
					service, err := connect(ctx)
					if err != nil {
						return err
					}
					defer service.Close()
					profileAddress, err := router.ProfileAddress()
					if err != nil {
						helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrProfileAddress")
						return err
					}
					if profileAddress != "" {
						// it logs why it fails; the API goes on without it
						go func() { _ = service.ProfileServerMain(ctx, profileAddress) }()
					}
					return service.HTTPServerMain(ctx, logger)
				},
			}, {
				Name:      "migration",
				Usage:     "migration new NAME|run|status",
				ArgsUsage: "new NAME | run | status",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					switch cmd.Args().First() {
					case "new":
						// needs no .env and no database
						path, err := migrations.CreateMigrationFile(strings.Join(cmd.Args().Tail(), " "))
						if err != nil {
							return err
						}
						_, _ = os.Stdout.WriteString(path + "\n")
						return nil
					case "run":
						now := time.Now()
						service, err := connect(ctx)
						if err != nil {
							return err
						}
						defer service.Close()
						helper.Log(ctx, slog.LevelInfo, helper.Sprintf("migrations are up to date (%s)", time.Since(now)), ctxt, "")
						return nil
					case "status":
						service, err := router.MakeHandler(ctx, config.Load())
						if err != nil {
							helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMakeHandler")
							return err
						}
						defer service.Close()
						statuses, err := service.Migrator.FindStatuses(ctx)
						if err != nil {
							helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrFindStatuses")
							return err
						}
						return printMigrations(statuses)
					default:
						return errors.New("requires a parameter: new NAME | run | status")
					}
				},
			}, {
				Name:  "seed",
				Usage: "create the demo store (demo@lestari.id)",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					service, err := connect(ctx)
					if err != nil {
						return err
					}
					defer service.Close()
					info, err := seeds.Demo(ctx, service.NewApp(logger), service.SeedDeps())
					if err != nil {
						helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrDemo")
						return err
					}
					helper.Log(ctx, slog.LevelInfo, helper.Sprintf("demo store ready: %s / %s (store %s)", info.Email, info.Password, info.StoreID), ctxt, "")
					return nil
				},
			}, {
				Name:  "routes",
				Usage: "list every endpoint",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					service := router.NewService(config.Load(), nil, nil)
					routes := service.Routes(service.NewApp(logger))
					sort.Strings(routes)
					for _, r := range routes {
						_, _ = os.Stdout.WriteString(r + "\n")
					}
					_, _ = os.Stderr.WriteString(helper.Sprintf("%d endpoints\n", len(routes)))
					return nil
				},
			},
		},
	}
	err := cmd.Run(ctx, os.Args)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrRun")
	}
	return err
}

// printMigrations shows when each migration was created, in the time zone of APP_TIMEZONE.
func printMigrations(statuses []migrations.Status) error {
	table := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	_, _ = fmt.Fprintln(table, "status\tversion\tcreated\tdescription")
	for _, status := range statuses {
		state := "down"
		if status.IsUp {
			state = "up"
		}
		description := status.Description
		if !status.HasFile {
			description += " (no file)"
		}
		created := time.Unix(0, status.Version).In(helper.Location).Format("2006-01-02 15:04")
		_, _ = fmt.Fprintf(table, "%s\t%d\t%s\t%s\n", state, status.Version, created, description)
	}
	return table.Flush()
}

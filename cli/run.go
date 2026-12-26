package cli

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"
	"golang.org/x/sync/errgroup"

	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/router"
)

func runCommand(logger *slog.Logger) *cli.Command {
	ctxt := "Cli-RunCommand"
	return &cli.Command{
		Name:    "run",
		Aliases: []string{"serve"},
		Usage:   "migrate, then serve the API",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			cfg := config.Load()
			if err := cfg.Validate(); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrValidate")
				return err
			}
			shutdownTimeout, err := router.ShutdownTimeout()
			if err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrShutdownTimeout")
				return err
			}
			profileAddress, err := router.ProfileAddress()
			if err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrProfileAddress")
				return err
			}
			service, err := router.MakeHandler(ctx, cfg)
			if err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMakeHandler")
				return err
			}
			defer service.Close()
			if err = service.Migrator.Migrate(ctx); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMigrate")
				return err
			}
			// graceful stop: SIGTERM (systemd, docker, kill) or Ctrl-C ends stop; the HTTP server and the job consumers
			// then start nothing new and finish what runs, for up to shutdownTimeout, before the pools close.
			// A part failing (the port taken) stops the others too.
			signalled, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stopSignals()
			g, stop := errgroup.WithContext(signalled)
			g.Go(func() error {
				return service.HTTPServerMain(stop, logger, shutdownTimeout)
			})
			// what runs keeps its context through a stop: a job isn't cut halfway
			work := context.WithoutCancel(ctx)
			g.Go(func() error {
				return service.Consume(stop, work)
			})
			if profileAddress != "" {
				g.Go(func() error {
					return service.ProfileServerMain(stop, profileAddress)
				})
			}
			done := make(chan error, 1)
			go func() {
				done <- g.Wait()
			}()
			select {
			case err = <-done:
			case <-stop.Done():
				helper.Log(ctx, slog.LevelInfo, helper.Sprintf("stopping: waiting up to %s for requests and jobs", shutdownTimeout), ctxt, "")
				select {
				case err = <-done:
				// the parts each give up after shutdownTimeout; a little more for them to return
				case <-time.After(shutdownTimeout + 5*time.Second):
					err = errors.New("stop: gave up waiting for requests and jobs")
				}
			}
			if err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrWait")
				return err
			}
			helper.Log(ctx, slog.LevelInfo, "stopped", ctxt, "")
			return nil
		},
	}
}

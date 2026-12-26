package cli

import (
	"context"
	"log/slog"
	"os"
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/router"
)

func routesCommand(logger *slog.Logger) *cli.Command {
	return &cli.Command{
		Name:  "routes",
		Usage: "list every endpoint",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			// needs no database
			service := router.NewService(config.Load(), nil, nil, nil)
			routes := service.Routes(service.NewApp(logger))
			slices.Sort(routes)
			for _, route := range routes {
				_, _ = os.Stdout.WriteString(route + "\n")
			}
			_, _ = os.Stderr.WriteString(helper.Sprintf("%d endpoints\n", len(routes)))
			return nil
		},
	}
}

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
	"log/slog"
	"os"
	"time"

	"github.com/roysitumorang/lestari-backend/cli"
	"github.com/roysitumorang/lestari-backend/helper"
)

func main() {
	ctx := context.Background()
	if err := cli.Run(ctx, os.Args); err != nil {
		helper.Capture(ctx, slog.LevelError, err, "Main", "ErrRun")
		// a failed command or startup check exits non-zero, so systemd, docker and scripts see the failure
		helper.FlushErrorReports(10 * time.Second)
		os.Exit(1)
	}
	helper.FlushErrorReports(10 * time.Second)
}

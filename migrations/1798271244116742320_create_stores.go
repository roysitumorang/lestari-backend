package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271244116742320,
		Description: "create stores",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			// A store owns its branches; what happens in the shop belongs to a branch. Money is numeric(18,2), a
			// quantity numeric(18,3).
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE stores (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, name text NOT NULL
					, created_at timestamptz NOT NULL DEFAULT now()
					, updated_at timestamptz NOT NULL DEFAULT now()
				)`,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE stores"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

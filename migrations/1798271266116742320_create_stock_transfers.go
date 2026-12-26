package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271266116742320,
		Description: "create stock transfers",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE stock_transfers (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, store_id UUID NOT NULL REFERENCES stores (id) ON UPDATE CASCADE ON DELETE CASCADE
					, transfer_number text NOT NULL
					, from_branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE
					, to_branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE
					, transfer_date date NOT NULL
					, requires_confirmation boolean NOT NULL DEFAULT false
					, status text NOT NULL
					, note text
					, reject_reason text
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
			if _, err = tx.Exec(ctx, "DROP TABLE stock_transfers"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

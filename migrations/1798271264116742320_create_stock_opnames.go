package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271264116742320,
		Description: "create stock opnames",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE stock_opnames (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, code text NOT NULL
					, opname_date date NOT NULL
					, performed_by_name text NOT NULL
					, performed_by_role text NOT NULL
					, status text NOT NULL DEFAULT 'pending'
					, note text
					, reject_reason text
					, decided_at timestamptz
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
			if _, err = tx.Exec(ctx, "DROP TABLE stock_opnames"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

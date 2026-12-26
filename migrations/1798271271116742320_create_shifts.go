package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271271116742320,
		Description: "create shifts",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE shifts (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, cash_drawer_id UUID REFERENCES cash_drawers (id) ON UPDATE CASCADE ON DELETE SET NULL
					, cashier_id UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE SET NULL
					, opened_at timestamptz NOT NULL DEFAULT now()
					, closed_at timestamptz
					, opening_cash numeric(18,2) NOT NULL DEFAULT 0
					, actual_cash numeric(18,2)
					-- [{value, quantity}]: the notes and coins counted, which add up to the cash
					, opening_denominations jsonb NOT NULL DEFAULT '[]'
					, closing_denominations jsonb NOT NULL DEFAULT '[]'
					-- required when actual_cash is not the expected cash
					, difference_reason text
				)`,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE shifts"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

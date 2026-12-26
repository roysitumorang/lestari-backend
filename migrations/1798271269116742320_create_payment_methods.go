package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271269116742320,
		Description: "create payment methods",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE payment_methods (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, name text NOT NULL
					, type text NOT NULL
					, code text
					, mdr_type text
					, mdr_value numeric(12,3)
					, charge_fee_to_customer boolean NOT NULL DEFAULT false
					, edc_card_rates jsonb NOT NULL DEFAULT '[]'
					, is_active boolean NOT NULL DEFAULT true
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
			if _, err = tx.Exec(ctx, "DROP TABLE payment_methods"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

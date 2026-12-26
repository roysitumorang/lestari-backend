package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271275116742320,
		Description: "create purchases",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE purchases (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, receipt_number text NOT NULL
					, staff_id UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE SET NULL
					, staff_name text NOT NULL DEFAULT ''
					, purchase_date date NOT NULL
					, invoice_number text
					, payment_method text
					, subtotal numeric(18,2) NOT NULL DEFAULT 0
					, discount_total numeric(18,2) NOT NULL DEFAULT 0
					, tax_total numeric(18,2) NOT NULL DEFAULT 0
					, fee_total numeric(18,2) NOT NULL DEFAULT 0
					, grand_total numeric(18,2) NOT NULL DEFAULT 0
					, note text
					, created_at timestamptz NOT NULL DEFAULT now()
					, updated_at timestamptz NOT NULL DEFAULT now()
				)`,
				"CREATE UNIQUE INDEX purchases_unique_branch_id_receipt_number_idx ON purchases (branch_id, receipt_number)",
			} {
				if _, err = tx.Exec(ctx, query); err != nil {
					helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
					return
				}
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE purchases"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

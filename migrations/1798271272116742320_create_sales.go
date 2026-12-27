package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271272116742320,
		Description: "create sales",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE sales (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					-- empty for a sale outside a shift
					, shift_id UUID REFERENCES shifts (id) ON UPDATE CASCADE ON DELETE SET NULL
					, receipt_number text NOT NULL
					-- when the customer paid; created_at is later for a sale made offline
					, sold_at timestamptz NOT NULL
					, payment_method text NOT NULL DEFAULT 'cash'
					, subtotal numeric(18,2) NOT NULL DEFAULT 0
					, discount_total numeric(18,2) NOT NULL DEFAULT 0
					, tax_id UUID REFERENCES taxes (id) ON UPDATE CASCADE ON DELETE SET NULL
					, tax_name text
					, tax_rate numeric(6,3)
					, tax_total numeric(18,2) NOT NULL DEFAULT 0
					, service_charge numeric(18,2) NOT NULL DEFAULT 0
					, fee_total numeric(18,2) NOT NULL DEFAULT 0
					, rounding numeric(18,2) NOT NULL DEFAULT 0
					, grand_total numeric(18,2) NOT NULL DEFAULT 0
					, paid_amount numeric(18,2) NOT NULL DEFAULT 0
					, change_amount numeric(18,2) NOT NULL DEFAULT 0
					, cost_total numeric(18,2) NOT NULL DEFAULT 0
					, profit numeric(18,2) NOT NULL DEFAULT 0
					, mdr_rate numeric(8,3) NOT NULL DEFAULT 0
					, mdr_amount numeric(18,2) NOT NULL DEFAULT 0
					, label text
					, note text
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
					, updated_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, updated_at timestamptz NOT NULL
					, deleted_by UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, deleted_at timestamptz
					, deletion_reason text
					-- a deleted row says who deleted it, when and why
					, CONSTRAINT sales_check_deleted CHECK (NUM_NONNULLS(deleted_by, deleted_at, NULLIF(TRIM(deletion_reason), '')) IN (0, 3))
				)`,
				"CREATE INDEX sales_branch_id_sold_at_idx ON sales (branch_id, sold_at)",
				"CREATE UNIQUE INDEX sales_unique_branch_id_receipt_number_idx ON sales (branch_id, receipt_number)",
				"CREATE INDEX sales_shift_id_idx ON sales (shift_id) WHERE shift_id IS NOT NULL",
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
			if _, err = tx.Exec(ctx, "DROP TABLE sales"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

package migrations

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// 0006_shift_cash
//
// Counts the cash of a shift: the notes and coins at opening and closing, the refunds and expenses paid from the
// drawer, and why the counted cash differs from the expected cash. The totals of cash put in and taken out that a
// cashier typed at closing are replaced by the expenses of the shift; what old shifts had is kept as their reason.
func init() {
	Migrations[1798266000000000000] = func(ctx context.Context, tx pgx.Tx) (err error) {
		_, err = tx.Exec(ctx, `ALTER TABLE shifts
	ADD COLUMN opening_denominations JSONB NOT NULL DEFAULT '[]'::jsonb
	, ADD COLUMN closing_denominations JSONB NOT NULL DEFAULT '[]'::jsonb
	, ADD COLUMN difference_reason TEXT;
UPDATE shifts SET difference_reason = CONCAT('Cash in ', cash_in, ', cash out ', cash_out) WHERE cash_in <> 0 OR cash_out <> 0;
ALTER TABLE shifts DROP COLUMN cash_in, DROP COLUMN cash_out;
ALTER TABLE returns ADD COLUMN shift_id UUID REFERENCES shifts(id) ON DELETE SET NULL;
ALTER TABLE finance_entries ADD COLUMN shift_id UUID REFERENCES shifts(id) ON DELETE SET NULL;
CREATE INDEX ON sales (shift_id) WHERE shift_id IS NOT NULL;
CREATE INDEX ON returns (shift_id) WHERE shift_id IS NOT NULL;
CREATE INDEX ON finance_entries (shift_id) WHERE shift_id IS NOT NULL;`)
		return
	}
}

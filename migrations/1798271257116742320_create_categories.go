package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271257116742320,
		Description: "create categories",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			// Categories, taxes, discounts and products are shared by the whole store.
			for _, query := range []string{
				`CREATE TABLE categories (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, store_id UUID NOT NULL REFERENCES stores (id) ON UPDATE CASCADE ON DELETE CASCADE
					, name text NOT NULL
					, color text
					, sort_order integer
					, description text
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
					, updated_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, updated_at timestamptz NOT NULL
					, deleted_by UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, deleted_at timestamptz
					, deletion_reason text
					-- a deleted row says who deleted it, when and why
					, CONSTRAINT categories_check_deleted CHECK (NUM_NONNULLS(deleted_by, deleted_at, NULLIF(TRIM(deletion_reason), '')) IN (0, 3))
				)`,
				"CREATE INDEX categories_store_id_idx ON categories (store_id)",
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
			if _, err = tx.Exec(ctx, "DROP TABLE categories"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271252116742320,
		Description: "create notifications",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE notifications (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, store_id UUID NOT NULL REFERENCES stores (id) ON UPDATE CASCADE ON DELETE CASCADE
					, branch_id UUID REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, source text NOT NULL DEFAULT 'back_office'
					, title text NOT NULL
					, message text NOT NULL
					, link_route text
					, attachment_url text
					, read_at timestamptz
					-- the values of the {placeholders} in title and message, which are English and translated when read
					, params jsonb NOT NULL DEFAULT '{}'
					, created_at timestamptz NOT NULL DEFAULT now()
				)`,
				"CREATE INDEX notifications_store_id_created_at_idx ON notifications (store_id, created_at DESC)",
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
			if _, err = tx.Exec(ctx, "DROP TABLE notifications"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

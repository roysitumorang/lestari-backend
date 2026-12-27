package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271246116742320,
		Description: "create users",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE users (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, store_id UUID NOT NULL REFERENCES stores (id) ON UPDATE CASCADE ON DELETE CASCADE
					, branch_id UUID REFERENCES branches (id) ON UPDATE CASCADE
					, name text NOT NULL
					, username text
					, email text NOT NULL
					, password_hash text NOT NULL
					, phone text
					, role text NOT NULL CHECK (role IN ('owner', 'cashier'))
					, address text
					, birth_year integer
					, gender text
					, avatar_url text
					, status text NOT NULL DEFAULT 'active'
					, two_factor_secret text
					, two_factor_pending text
					, two_factor_enabled boolean NOT NULL DEFAULT false
					, recovery_codes text[] NOT NULL DEFAULT '{}'
					, notifications jsonb NOT NULL DEFAULT '{}'
					, last_login_at timestamptz
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
					, updated_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, updated_at timestamptz NOT NULL
					, deleted_by UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, deleted_at timestamptz
					, deletion_reason text
					-- a deleted row says who deleted it, when and why
					, CONSTRAINT users_check_deleted CHECK (NUM_NONNULLS(deleted_by, deleted_at, NULLIF(TRIM(deletion_reason), '')) IN (0, 3))
				)`,
				"CREATE UNIQUE INDEX users_unique_email_idx ON users (lower(email)) WHERE deleted_at IS NULL",
				"CREATE INDEX users_store_id_idx ON users (store_id)",
				// a store and its first branch exist before their owner: their references are checked at the end of the transaction
				"ALTER TABLE stores ADD CONSTRAINT stores_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT DEFERRABLE INITIALLY DEFERRED",
				"ALTER TABLE stores ADD CONSTRAINT stores_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT DEFERRABLE INITIALLY DEFERRED",
				"ALTER TABLE stores ADD CONSTRAINT stores_deleted_by_fkey FOREIGN KEY (deleted_by) REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT DEFERRABLE INITIALLY DEFERRED",
				"ALTER TABLE branches ADD CONSTRAINT branches_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT DEFERRABLE INITIALLY DEFERRED",
				"ALTER TABLE branches ADD CONSTRAINT branches_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT DEFERRABLE INITIALLY DEFERRED",
				"ALTER TABLE branches ADD CONSTRAINT branches_deleted_by_fkey FOREIGN KEY (deleted_by) REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT DEFERRABLE INITIALLY DEFERRED",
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
			if _, err = tx.Exec(ctx, "DROP TABLE users CASCADE"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}

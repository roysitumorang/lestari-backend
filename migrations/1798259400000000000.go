package migrations

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// 0004_remove_unused_features
//
// Deletes the data of the removed features for good: missions, referrals, loans, integrations, subscription
// billing (plans, premium coins, vouchers, plugins, storage quotas), PPOB and online selling. Stock movements
// that online orders caused stay, so stock histories still add up.
func init() {
	Migrations[1798259400000000000] = func(ctx context.Context, tx pgx.Tx) (err error) {
		_, err = tx.Exec(ctx, `DROP TABLE mission_claims, store_integrations, loan_applications
	, invoices, store_plugins, voucher_redemptions, vouchers
	, ppob_prices, ppob_transactions, ppob_deposits
	, catalog_order_items, catalog_orders, catalog_payment_accounts, store_ratings, link_page_visits;

ALTER TABLE stores
	DROP COLUMN plan
	, DROP COLUMN plan_expires_at
	, DROP COLUMN coin_balance
	, DROP COLUMN reward_balance
	, DROP COLUMN referral_code
	, DROP COLUMN referred_by_store_id
	, DROP COLUMN storage_quota_mb
	, DROP COLUMN storage_extra_expires_at;
ALTER TABLE branches DROP COLUMN subscription_expires_at;
ALTER TABLE users DROP COLUMN ppob_pin_hash;
ALTER TABLE products
	DROP COLUMN show_in_online_store
	, DROP COLUMN online_description;

DELETE FROM settings WHERE key IN ('online-store', 'link-page', 'qr-order', 'catalog');
UPDATE settings SET value = value - 'show_feedback_link' WHERE key = 'receipt' AND value ? 'show_feedback_link';

UPDATE users SET permissions = ARRAY_REMOVE(ARRAY_REMOVE(permissions, 'ppob'), 'online_store')
WHERE permissions && ARRAY['ppob', 'online_store'];
UPDATE users SET notifications = notifications #- '{app,billing}' #- '{app,ppob}' #- '{email,billing}' #- '{whatsapp,billing}'
WHERE JSONB_TYPEOF(notifications) = 'object';

-- messages stay readable; links to pages that are gone do not
UPDATE notifications SET link_route = NULL
WHERE link_route IN ('missions', 'billing', 'branch-billing', 'plugins', 'storage', 'referral', 'integrations', 'loans', 'online-store', 'link-page', 'qr-order')
	OR link_route LIKE 'catalog-%'
	OR link_route LIKE 'ppob-%';`)
		return
	}
}

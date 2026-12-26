# Changelog

Notable changes to this project. Versions follow [Semantic Versioning](https://semver.org/).

## Unreleased

This version removes features. **Back up the database before upgrading:** the migration deletes their data for good.

### Removed

- **Growth extras:** reward missions, referral program, business loans and integrations
- **Subscription billing:** plans, premium coins, vouchers, invoices, paid plugins, branch renewals, storage quotas and the payment webhook
- **PPOB:** deposits, price lists, sales, the PPOB PIN and the PPOB report
- **Online selling:** online orders, payout accounts, online store, link page, QR ordering and store ratings

These endpoints now answer `404`. `active_plugins`, `store.plan` and `store.plan_expires_at` are gone from the signed-in user, `show_in_online_store` and `online_description` from products, `subscription_expires_at` from branches, and the `ppob` and `online_store` access rights from staff.

### Changed

- Features that needed a plugin are always available. A service charge or rounding that was switched on but inactive without the plugin now applies to new sales
- `GET /settings/storage` reports the space used, without a quota

Sales, purchases, stock and stock history are not affected.

## 1.0.0 - 2026-12-26

First release of the Lestari back-office API: point of sale, stock, purchasing, finance and multi-branch management for small shops.

### Highlights

- **344 endpoints** under `/api/v1`, documented with an example for each in Swagger UI (`/swagger/index.html`, outside production mode)
- **Sales:** sales with promotions, customer-type and wholesale prices, points, service charge, tax, fees and rounding; cashier shifts, returns, receipts and delivery notes
- **Stock:** products with variants, ingredients and barcodes, stock movements, stock opname, and transfers between branches
- **Purchasing and debts:** purchases with weighted-average cost, payables, receivables, their payments and returns
- **Online orders:** order status workflow that takes and returns stock, payment accounts and invoices
- **Reports:** dashboard, profit and loss, cash flow, sales, purchases, taxes and more, exported to XLSX, CSV or PDF
- **Accounts:** branches, staff roles, attendance, activity log and billing with paid plugins
- **Two languages:** messages and generated documents in English or Bahasa Indonesia, chosen by `Accept-Language`

### Security

- bcrypt passwords and PINs, short-lived JWT access tokens and rotating refresh tokens
- Two-step verification with an authenticator app and recovery codes
- In production the server refuses to start with a placeholder `JWT_SECRET` or one shorter than 32 characters

### Requirements

- PostgreSQL 18 or later (primary keys use `uuidv7()`)
- Go 1.27 or later to build from source, or Docker

### Getting started

1. Copy `.env.sample` to `.env` and set `DB_WRITE_URL` and a random `JWT_SECRET` (`openssl rand -hex 32`). For production also set `ENV=production`, `PUBLIC_URL` and `CORS_ORIGINS`.
2. Run `make run`, or `docker compose up --build`. Migrations run when the server starts.
3. Optional, on a test database only: `make seed` creates a demo store with a publicly known password.

### Known limitations

- **One-time codes and invitations are only written to the server log.** Connect an SMS, WhatsApp or e-mail provider through the `services.Sender` interface.
- **Payments are manual transfers.** Connect a payment gateway through the `services.Payments` interface; it confirms payments through the signed `POST /webhooks/payments`.
- **PPOB has price lists and reports but no live supplier.** Connect an aggregator to sell top-ups and bill payments for real.
- Passwords are base64-encoded by the clients, which is not encryption. Serve the API over HTTPS.

### Works with

`lestari-client` v1.0.0 and `lestari-mobile` v1.0.0

# Changelog

Notable changes to this project. Versions follow [Semantic Versioning](https://semver.org/).

## Unreleased

Lestari becomes a point of sale for one shop, run by an owner and cashiers, with a cashier app that works offline.

**Back up the database before upgrading.** Two migrations delete the data of the removed features for good. Settle open customer and supplier debts first: afterwards every sale and purchase counts as paid in full.

### Added

- **Offline sync for a cashier app:** `GET /sync` downloads products, prices, stock and settings; `POST /sync` uploads shifts, sales and returns. Sending the same records twice stores them once
- **Cash of a shift:** notes and coins are counted at opening and closing and must add up; expenses (amount and description) are recorded in the shift; a count that differs from the expected cash needs a reason. All of it is in the shift report and PDF
- **Prices per branch:** every branch has its own selling price, cost and stock for a shared product list
- **`BRANCHES_ENABLED`:** the endpoints for several branches are closed unless it is `1`. `GET /auth/me` and the sign-in answer report it in `features.branches`
- **`REGISTRATION_ENABLED`:** `POST /auth/register` is closed unless it is `1`

### Changed

- **Expected cash** now subtracts cash refunds and expenses, so a correct count no longer looks short. `POST /shifts/{id}/close` no longer takes `cash_in` and `cash_out`; what old shifts had is kept in their reason
- Sales and refunds are refused for a shift that is closed or of another branch
- **Sign-up is closed by default.** It was open to anyone who could reach the server
- **Two roles, checked by the server.** Cashiers reach only selling, returns, shifts, sync and their own account, and never see cost prices or profit. Access rights were stored before but not checked. Administrators and managers become cashiers, so give the owner account to whoever manages the shop
- Products, categories, taxes and discounts are shared by the whole store. Copies of a product in several branches become one product, with the price and stock each branch had
- `GET /branch-products` has its own `id` plus `product_id`; a branch no longer has a login of its own
- A customer can no longer return more of an item than is left of the sale after earlier returns
- A service charge or rounding that was switched on but inactive without its plugin now applies to new sales

### Removed

- **Customers and suppliers**, customer types, points, credit sales and purchases, payables and receivables. Their names are kept in the notes of the sales and purchases
- **Promotions, commissions, staff attendance, support access** and access rights
- **Reports:** visitors, points, promotions, fees on purchases and MDR fees. The MDR still counts in profit and loss
- **Growth extras:** reward missions, referral program, business loans and integrations
- **Subscription billing:** plans, premium coins, vouchers, invoices, paid plugins, branch renewals, storage usage and the payment webhook
- **PPOB** and **online selling** (orders, online store, link page, QR ordering, store ratings)
- Copying products to a branch: a new branch has every product from the start

The API goes from 344 to 194 operations; removed ones answer `404`.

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

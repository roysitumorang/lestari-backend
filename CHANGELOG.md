# Changelog

Notable changes to this project. Versions follow [Semantic Versioning](https://semver.org/).

## Unreleased

Lestari becomes a point of sale for one shop, run by an owner and cashiers, with a cashier app that works offline.

**A database of 1.0.0 cannot be upgraded.** Create a new, empty one. The server refuses to start with an old database and changes nothing in it.

### Added

- **Offline sync for a cashier app:** `GET /sync` downloads products, prices, stock and settings; `POST /sync` uploads shifts, sales and returns. Sending the same records twice stores them once
- **Cash of a shift:** notes and coins are counted at opening and closing and must add up; expenses (amount and description) are recorded in the shift; a count that differs from the expected cash needs a reason. All of it is in the shift report and PDF
- **Prices per branch:** every branch has its own selling price, cost and stock for a shared product list
- **`BRANCHES_ENABLED`:** the endpoints for several branches are closed unless it is `1`. `GET /auth/me` and the sign-in answer report it in `features.branches`
- **Emails through KIRIM.EMAIL:** codes and invitations are really sent once `KIRIMEMAIL_USERNAME`, `KIRIMEMAIL_TOKEN` and `KIRIMEMAIL_DOMAIN` are set
- **Stock per variant:** a variant is a product of its own under a parent, with its own SKU, barcode, price, cost and stock. Sales, returns, stock opname, transfers, recipes and sync name the variant by `product_id`. `variants` of a product is now this list instead of free JSON; `GET /products?sellable=1` lists what is sold, and the report on sold products takes `group_by=product`
- **Stock on the product form:** `PUT /products/{id}` changes the stock of a product and of its variants, and records it in the stock history. With `stock_shown`, the stock the form showed, sales made meanwhile keep counting
- **Barcodes:** a product or variant saved without one gets an EAN-13 for use in the shop, starting with 200. Two products cannot share a barcode, and the barcode sheet prints EAN-13 bars for such codes
- **Product names are written the same way** whoever types them: `obh combi plus 60ML` is saved as `OBH Combi Plus 60ml`, also for variants and imports. A word typed with a capital keeps its letters
- **`lestari seed products`:** adds the products of an .xlsx or .csv file to a store, with their categories and stock
- **Who changed what:** every record says who created, changed and deleted it, and when. The activity log holds every change with its old and new values, saved together with the change
- **Nothing is really deleted.** A deletion needs a `deletion_reason`
- **Kafka for background jobs:** stock recalculation, the daily sales rebuild and invitations are queued on `KAFKA_BROKERS`. A failed job is tried 5 times. The server also starts and runs without Kafka: jobs wait in the database and are published once it is back, also when it crashes halfway or loses its data. `JOB_QUEUE_DRIVER=postgres` does without Kafka
- **`ERROR_REPORT_EMAIL`:** gets an email for errors of the server, with file, line and stack trace
- **`REGISTRATION_ENABLED`:** `POST /auth/register` is closed unless it is `1`

### Fixed

- A server that was frozen during a background job can no longer save its changes after another server took the job over
- Two people who edit the same record at the same time both keep their change
- Deleting a sale gives back only the goods that had not been returned yet, and its refunds go with it
- `make profile` works: the server serves pprof on `PORT_PROFILE`, on `127.0.0.1` only

### Changed

- Sales and returns have `sold_at` and `returned_at`; `created_at` is when the server stored them. `POST /sync` and `POST /sales` take the new names, and expenses of a shift have `spent_at`
- Cashier names come from the account, so a new name also shows on old receipts
- **Makefile:** `make build` and `make run` make a debug build with the race detector; add `release` for the shop's server, as in `make run release`. `make stop` waits for running requests
- `POST /staff/{id}/resend-invitation` answers before the email is sent; sending is tried again when it fails
- `SENTRY_ENABLED` and `SENTRY_DSN` are gone; they never did anything
- **Build flags:** the name, commit and build time are now set in package `build` (`build.AppName`, `build.Commit`, `build.Time`), not `config`
- **`SHUTDOWN_TIMEOUT`** sets how long a stop waits for running requests and jobs: 20 seconds by default, 15 before
- **Migrations:** one file per table, named after what it does, with `Up` and `Down`. `lestari migration status` lists them, and `migration new` needs a name
- **Expected cash** now subtracts cash refunds and expenses, so a correct count no longer looks short. `POST /shifts/{id}/close` no longer takes `cash_in` and `cash_out`
- Sales and refunds are refused for a shift that is closed or of another branch
- **Sign-up is closed by default.** It was open to anyone who could reach the server
- **Logging:** every request is a line of JSON, in production too, with the `request_id` of the answer. An error of the database is logged once instead of by every layer it passes
- **Two roles, checked by the server.** Cashiers reach only selling, returns, shifts, sync and their own account, and never see cost prices or profit. Access rights were stored before but not checked. There are no administrators and managers any more
- Products, categories, taxes and discounts are shared by the whole store.
- `GET /branch-products` has its own `id` plus `product_id`; a branch no longer has a login of its own
- A customer can no longer return more of an item than is left of the sale after earlier returns
- A service charge or rounding that was switched on but inactive without its plugin now applies to new sales

### Removed

- Data reset (`/settings/reset-data`)
- **Purchases** and purchase returns, their reports, `purchase_total` in profit and loss, and `applies_to` of fees. `stock_valuation_method`, which was stored but never used, is gone too. The owner edits stock and prices of a product instead
- **Customers and suppliers**, customer types, points, credit sales, payables and receivables
- **Promotions, commissions, staff attendance, support access** and access rights
- **Reports:** visitors, points, promotions and MDR fees. The MDR still counts in profit and loss
- **Growth extras:** reward missions, referral program, business loans and integrations
- **Subscription billing:** plans, premium coins, vouchers, invoices, paid plugins, branch renewals, storage usage and the payment webhook
- **PPOB** and **online selling** (orders, online store, link page, QR ordering, store ratings)
- **Phone number verification:** the endpoints and `phone_verified`
- Copying products to a branch: a new branch has every product from the start

The API goes from 344 to 178 operations; removed ones answer `404`.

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

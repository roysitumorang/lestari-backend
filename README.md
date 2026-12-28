# lestari-backend

REST API for **Lestari**, a point of sale for a small shop run by an owner and cashiers. It implements every endpoint the
[lestari-client](https://github.com/roysitumorang/lestari-client) calls — the contract is the client's
[`ENDPOINTS.md`](https://github.com/roysitumorang/lestari-client/blob/dev/ENDPOINTS.md) — plus the endpoints a cashier app needs to sell offline and sync.

| | |
|---|---|
| Language | Go 1.27 |
| HTTP | [Fiber v3](https://github.com/gofiber/fiber) |
| Database | PostgreSQL 18 via [pgx v5](https://github.com/jackc/pgx) (pool); primary keys are `UUID DEFAULT uuidv7()` |
| Background jobs | [Kafka](https://kafka.apache.org) via [franz-go](https://github.com/twmb/franz-go), or PostgreSQL alone |
| JSON | [goccy/go-json](https://github.com/goccy/go-json) (also Fiber's encoder/decoder) |
| Auth | JWT access tokens ([golang-jwt v5](https://github.com/golang-jwt/jwt), HS256) + rotating refresh tokens, bcrypt passwords, TOTP two-step verification |
| Files | XLSX/CSV via excelize, PDFs (receipts, barcode sheets, reports) by a built-in writer, QR codes via go-qrcode |

## Quick start

```bash
cp .env.sample .env             # adjust DB_WRITE_URL and JWT_SECRET
docker compose up -d db kafka   # or use your own PostgreSQL and Kafka
make seed                       # migrate + demo store: demo@lestari.id / demo12345
make run                        # http://localhost:8080/api/v1
```

Point the client at it (`js/config.js` → `apiBaseUrl: 'http://localhost:8080/api/v1'`), serve the client folder
(e.g. `python3 -m http.server 5500`) and sign in with the demo account.

Everything in Docker: set `JWT_SECRET` in `.env` (`openssl rand -hex 32`), then `docker compose up --build` (API on :8080, migrations run on start). Seed once with
`docker compose run --rm api seed`.

### Create your own store

Sign-up is closed by default, because it is public. To create your owner account:

1. Start the server with `REGISTRATION_ENABLED=1`.
2. Send the request below. The password travels base64-encoded.
3. Set `REGISTRATION_ENABLED=0` and restart.

```bash
curl http://localhost:8080/api/v1/auth/register -H 'Content-Type: application/json' -d "{
  \"store_name\": \"My Shop\", \"name\": \"Owner Name\", \"email\": \"owner@example.com\",
  \"password\": \"$(printf %s 'your-password' | base64)\"
}"
```

### Make

| Command | Does |
|---|---|
| `make build` | debug build, the default: race detector and no optimisations, for a debugger. Slower than a release |
| `make build release` | release build: stripped, and optimised with `default.pgo` if there is one. It needs a 64-bit Intel (since 2013) or AMD (since 2015) CPU |
| `make run`, `make run release` | builds, stops the running server and starts the new one in the background |
| `make stop` | stops the server and waits up to 30 seconds for running requests |

Both builds need a C compiler, and glibc to run. The Docker image has its own build and needs neither.

### Commands

```
lestari run             # run pending migrations, then serve HTTP (alias: serve)
lestari migration run   # apply migrations and exit
lestari migration status  # list the migrations, and whether each one ran
lestari migration new NAME  # create an empty migration file; NAME says what it does
lestari version         # version, commit and build time
lestari seed      # (re)create the demo store with sample data
lestari seed products --email OWNER FILE  # add the products of an .xlsx or .csv file
lestari routes    # list every endpoint
```

`seed products` takes the columns of the product import template, and `category`: a name, which is created when the store doesn't
have it. Every product gets a new barcode of the shop, also when the file has one, and a SKU when it has none. It saves the whole file or nothing, and skips names that the store already
has, so it can run again. `OWNER` is the email of the store's owner. In Docker:
`docker compose run --rm -v "$PWD/products.xlsx:/tmp/products.xlsx:ro" api seed products --email OWNER /tmp/products.xlsx`.
Keep such files out of the repository: they hold cost prices (`*.xlsx` in this folder is git-ignored).

### Configuration (environment)

| Variable | Default | |
|---|---|---|
| `DB_WRITE_URL` (or `DATABASE_URL`) | `postgres://postgres:postgres@localhost:5432/lestari?sslmode=disable` | |
| `JWT_SECRET` | a public placeholder | **required** in production and in Docker: at least 32 characters, e.g. from `openssl rand -hex 32`. The server refuses to start there with a placeholder or a shorter secret. |
| `ENV` (or `APP_ENV`) | `development` | `production` turns Swagger UI off and refuses a placeholder `JWT_SECRET` |
| `APP_ADDR` | `:8080` | listen address: `:8080`, `127.0.0.1:8080` or just `8080`; `make run` / `stop` read its port |
| `PORT_PROFILE` | – | serves pprof on `127.0.0.1` at this port, never on `APP_ADDR`; empty means off. `make profile` records 30 seconds of CPU into `default.pgo` |
| `SHUTDOWN_TIMEOUT` | `20s` | how long a stop (`make stop`, `docker stop`, Ctrl-C) waits for running requests and jobs. Keep it below the stop timeout of whatever stops the server |
| `DB_READ_URL` | same as write | optional read replica |
| `DB_MAX_CONNECTIONS` | pgx default | per pool of the server; `lestari migration` opens 2 and shows as `lestari-cli` in `pg_stat_activity` |
| `LOG_LEVEL` | `info` | `error` logs only errors: of the requests, only those with status 5xx |
| `JOB_QUEUE_DRIVER` | `kafka` | where background jobs wait: `kafka`, or `postgres` to use the `jobs` table and do without Kafka |
| `KAFKA_BROKERS` | – | **required** with `kafka`: comma-separated, e.g. `localhost:9092`. The server also starts and runs while they don't answer |
| `KAFKA_CONSUMER` | `group` | `group` or `share`, see [Background jobs](#background-jobs) |
| `KAFKA_SHARE_WORKERS` | `4` | with `share`: how many jobs a server runs at once, 1 to 20 |
| `ERROR_REPORT_EMAIL` | – | address that gets an email for every error of the server, with file, line and stack trace. Needs the KIRIM.EMAIL account below |
| `KIRIMEMAIL_USERNAME`, `KIRIMEMAIL_TOKEN`, `KIRIMEMAIL_DOMAIN` | – | the account at [KIRIM.EMAIL](https://smtp-docs.kirim.email) that sends the emails: username, API token and a domain verified there. Without them, messages go to the log |
| `KIRIMEMAIL_FROM`, `KIRIMEMAIL_FROM_NAME` | `noreply@<domain>`, `Lestari` | the sender; the address must belong to the domain |
| `KIRIMEMAIL_BASE_URL` | `https://smtp-app.kirim.email` | only to test against another server |
| `API_PREFIX` | `/api/v1` | |
| `CORS_ORIGINS` | *(all)* | comma-separated origins of the client, e.g. `https://backoffice.example.com` |
| `PUBLIC_URL` | `http://localhost:8080` | used to build upload and share links |
| `UPLOAD_DIR` | `./storage/uploads` | uploaded images/PDFs, served at `/uploads/…` |
| `ACCESS_TOKEN_TTL` / `REFRESH_TOKEN_TTL` | `1h` / `720h` | Go durations |
| `BRANCHES_ENABLED` | `0` | `1` opens the endpoints for several branches: branches, branch products, stock transfers and their reports. The clients read `features.branches` of the signed-in user and hide those screens while it is off |
| `REGISTRATION_ENABLED` | `0` | `1` opens `POST /auth/register`, the public sign-up of new stores. See [Create your own store](#create-your-own-store) |
| `APP_TIMEZONE` | `Asia/Jakarta` | database session time zone (dates in reports) |
| `BODY_LIMIT_MB` | `20` | |
| `TRUSTED_PROXIES` | `loopback` | reverse proxies whose `PROXY_HEADER` is believed for the client IP (activity logs, access log): comma-separated IPs/CIDRs and the keywords `loopback`, `private`, `linklocal`, `unix`; `none` = always use the TCP peer. nginx on the same machine needs the default; the API in Docker behind host nginx needs `private` (or the bridge subnet) |
| `PROXY_HEADER` | `X-Forwarded-For` | or `X-Real-IP`. A forwarded chain is walked right to left past trusted proxies, so clients cannot spoof their address |

## Migrations

| Command | Does |
|---|---|
| `make migration name=add_language_to_users` | creates `migrations/<version>_add_language_to_users.go`, an empty migration. It needs a name that says what the migration does |
| `make migration-status` | lists the migrations: `up` ran, `down` didn't, and `(no file)` ran but isn't in this version of the code |
| `lestari migration run` | only migrates, without starting the server |

The version is the time the file was created, in nanoseconds since 1970, and never changes afterwards. The server runs every
missing migration when it starts, in version order, also one that is older than the last one that ran. They share one
transaction, and servers that start together wait for each other.

Every table has its own migration, which creates it with its indexes and first rows; the view `product_details` has one too.
Tables come after the ones they refer to. Once a shop uses a version, its migrations never change: a new one changes the
table instead, and only that table. `Up` makes the change and `Down` undoes it. `Down` runs when `Up` fails; PostgreSQL rolls
everything back by itself, and logs an extra error because it refuses `Down` in a failed transaction.

The table `migrations` keeps the version, the description and the time of each one that ran. To change a description, rename
the file with it; a test compares the two.

**Databases of version 1.0.0 cannot be upgraded.** The server refuses to start with one and changes nothing in it. Create a
new, empty database; in Docker that means a new `pgdata` volume.

## Project layout

```
main.go                 entry point
cli/                    the commands, one file each: version, run, migration, seed, routes (urfave/cli)
build/                  name, version, commit and build time of the binary (ldflags)
config/                 environment, database pools, and the clients of outside services
externals/              those clients: KafkaClient, KirimEmailClient, and LogSender for development
router/handler.go       composition root: pools → repositories → services (Service)
router/consumer.go      runs the jobs that arrive through Kafka
router/http.go          Fiber app, middleware chain, controllers mounted per resource (+ integration tests)
controllers/            HTTP handlers, one file per entity; open the transaction, call services, write the envelope
sanitizers/             request → model / filter, with field validation messages
services/               business rules (interface + implementation), given the transaction by the caller
repositories/           SQL per entity (interface + implementation), read and write pools, BeginTx
models/                 entities, request bodies, filters with With…() builders, errors
middlewares/            JWT, refresh tokens, bcrypt, TOTP, auth middleware
migrations/             one Go file per table, applied in one transaction (see Migrations)
helper/                 response envelope, errors, principal, language, logging (Log / Capture)
i18n/                   English / Bahasa Indonesia: Lang.T(), Accept-Language parsing, dictionary (id.go)
export/                 XLSX, CSV, PDF writer (text, tables, Code 128, QR)
docs/                   generated Swagger spec (make doc), served at /swagger/index.html outside production
seeds/                  demo store, created through the HTTP API
```

Every entity has the same five files — `models/x_model.go`, `sanitizers/x_sanitizer.go`,
`repositories/x_repository.go`, `services/x_service.go`, `controllers/x_controller.go` — and every endpoint is an
explicit handler documented with a Swagger example (178 operations). The conventions they share:

- **Controllers** read the request through a sanitizer, take `time.Now()`, open the transaction when one is needed,
  call services and log every error with `helper.Log` before returning it.
- **Services** hold the business rules: pricing a sale (variant and wholesale prices, discounts, service charge,
  tax, fees, rounding), editing stock, shifts and returns.
- **Repositories** hold the SQL. An update compares every attribute with the stored row, writes only what changed
  and touches `updated_at` only then; nothing is written when nothing changed.
- Stock changes only in `StockRepository.ChangeStock`, which writes its history line; a product with ingredients moves the stock of its ingredients.
- JSON attribute names are lower-case `snake_case` everywhere.

### Who changed what

- Every business table has `created_by`, `created_at`, `updated_by`, `updated_at`, `deleted_by`, `deleted_at` and
  `deletion_reason`. Times come from Go. Rows that never change (stock history, uploads, the activity log) only have the first
  two; the lines of a sale, return, opname or transfer follow their document.
- Nothing is really deleted. Every delete endpoint needs `{"deletion_reason": "…"}`, and the database refuses a deleted row
  without a user, a time and a reason. A new query on such a table needs `deleted_at IS NULL`.
- The signed-in user travels in the context (`models.WithAuditor`); repositories read it with `by(ctx)`.
- `repositories/audit.go` writes the activity log: `audit` locks the rows (`FOR NO KEY UPDATE`), runs the write, and stores what
  changed as `{attribute: [old, new]}` in the same transaction; `auditNew` and `deleteRows` do the same for new and deleted rows.
  Passwords, tokens and codes never get into it.
- A record read inside a transaction is locked, so an update reads, compares and writes without anyone in between.
- `cashier_name` and `actor_name` in answers are the current name of the user. Product, tax and fee names stay on a sale as they
  were. `sold_at` and `returned_at` are when it happened; `created_at` is when the server stored it, later for offline records.

The reports are defined once each (row, summary, SQL, export columns) and share one runner
(`repositories/report_details.go`), so a list, its summary and its export always agree.

## Languages

The API answers in **English** or **Bahasa Indonesia**:

1. `Accept-Language` (`id`, `id-ID`, `en`, … with q-values) — both clients send it on every request;
2. otherwise the branch's display setting (`PUT /settings/display {"language": "id"}`);
3. otherwise English.

Translated: error and validation messages (`error.message`, `error.fields`), import row errors, notifications and
activity-log descriptions, dashboard alerts, outgoing codes and invitations, and generated files — report exports (XLSX / CSV / PDF titles,
column headers, status values), receipts, delivery notes, transfer notes and shift reports.
CRUD exports and import templates keep their machine headers (`sku`, `name`, …) so they can be imported again.
Responses carry `Content-Language` and `Vary: Accept-Language`.

Text is written in English with `{placeholders}` and translated where the language is known:

```go
return httpx.Invalid("items", "Row {row}: product not found.", "row", i+1)   // errors: rendered per request
a.notify(ctx, tx, store, &to, "back_office", "Transfer accepted", "Transfer {number} was received.", "report-transfers", "number", n)
tr := httpx.Lang(c).T                                                         // documents
d.Text(40, 790, 16, true, tr("DELIVERY NOTE"))
```

Notifications and activity logs are stored untranslated with their placeholder values (`params`) and translated when listed, so each reader sees their own language. The dictionary is
`i18n/id.go`; `go test ./i18n` fails when a message has no translation, when placeholders differ,
or when a message is built with `+` / `fmt.Sprintf` instead of a template. Terminology follows lestari-client
`js/i18n/id.js`.

## Behaviour worth knowing

- **Passwords are base64 on the wire.** `password`, `current_password`, `new_password` and
  `new_password_confirmation` (login, register, change password, cashier accounts, 2FA off) must be
  the base64 of the UTF-8 password (standard alphabet; unpadded is accepted). Anything else is a `422` field error.
  This is an encoding for transport, not encryption — run the API
  behind HTTPS. Passwords are stored as bcrypt hashes of the decoded value.
- **Ids are UUID v7.** Every table's primary key is `id UUID PRIMARY KEY DEFAULT uuidv7()` (PostgreSQL 18's built-in
  generator), and every foreign key / id array is `UUID` / `UUID[]`. The API never generates ids itself: inserts omit
  `id` and read it back with `RETURNING id`; only records made offline (`POST /sync`) bring their own, made on the phone. UUID v7 is time-ordered, so `ORDER BY id` still follows creation order
  and inserts stay index-friendly. In JSON ids are strings. A path id that is not a UUID answers `404`; a malformed id
  in a body answers `422` (field validation) or `400`. Provinces keep their Kemendagri number in `code`.
- **Roles.** There are two: the owner does everything, a cashier only what `middlewares/cashier.go` lists (sync, sales,
  returns, shifts, their own account); everything else answers `403`, including endpoints added later. Cashiers never
  receive cost prices or profit.
- **Branches.** A store has branches (one, the head office, to begin with). Products, categories, taxes and discounts
  are shared by the store; `branch_products` holds what belongs to a branch: its selling prices (also of units and
  variants), cost, product discount, stock, minimum stock and shelf. The view `product_details` reads both together.
  Every branch has a row for every product, and a new branch starts with all of them at head-office prices and without
  stock. Sales, shifts and cash belong to a branch. The owner picks the branch with `X-Branch-Id`; cashiers
  work in their own. `BRANCHES_ENABLED=0` only closes the endpoints about several branches.
- **Stock ledger.** Every stock change (opening stock, sale, product edit, adjustment, opname, transfer, return) goes through one function and writes `stock_movements`; `POST /inventory/stocks/recalculate`
  rebuilds stock from that ledger. Sales refuse to oversell unless the store setting `allow_negative_stock` is on.
- **Costing.** There are no purchase documents: the owner edits stock, `purchase_price` and `selling_price` of a
  product or variant. The cost applies to all of its stock; `POST /inventory/stocks/{id}/adjustments` with mode `add` and a
  `unit_cost` averages it by weight instead. A client sends the `stock` typed and the `stock_shown` before, and the server
  adds the difference, so sales made in between keep counting. Sales record
  the unit cost at the moment of sale, so profit reports stay correct when costs change. Products with a recipe
  (`ingredients`) deduct and cost their raw materials instead.
- **Pricing on a sale.** Variant price → wholesale tier → product discount → discount on the whole sale → service
  charge → tax (inclusive or exclusive) → fees → rounding. Sales are always paid in full.
- **Cash of a shift.** The cashier counts the notes and coins when opening and closing (`opening_denominations`,
  `closing_denominations`: rupiah from 100,000 down to 100); they must add up to the amount. Expected cash = opening cash +
  cash sales - cash refunds - expenses. A count that differs needs `difference_reason`. Expenses (amount and description)
  are finance entries with a `shift_id`: they count in the cash flow and in profit and loss, and only change in their shift
  while it is open. For an offline shift the difference is judged by the `expected_cash` the phone sends, because its sales
  may arrive later; the report always works it out from what is stored.
- **Offline sync.** A cashier app uploads first, then downloads, so the stock counts its own sales.
  - `POST /sync` takes shifts (with their expenses), sales and returns, each with a UUID v7 made on the phone. A record that is
    already stored answers `duplicate`, so repeating a request after a lost connection is safe. Every record is saved
    on its own; a `failed` one says why and stays on the phone.
  - A sale is stored with the amounts of its receipt, even if prices changed since, as long as they add up. It is
    accepted even when the stock does not cover it, because the goods have left the shop: the stock goes below zero
    and the store gets a notification.
  - `GET /sync` returns every product the first time and later, with `?since=<synced_at>`, only those changed or
    deleted. Categories, taxes, discounts, fees, payment methods, cash drawers and settings always come whole.
- **Updates are partial.** `PUT` writes only the attributes present in the body; send `null` to clear one.
- **Messages.** Codes and invitations go through the `services.Sender` interface, which `config/sender.go` creates:
  `externals.KirimEmailClient` (KIRIM.EMAIL) with the `KIRIMEMAIL_…` variables, otherwise `externals.LogSender`, which only
  writes them to the log.
- **Errors.** `helper.Capture` logs an error and, with `ERROR_REPORT_EMAIL`, emails it with file, line and stack trace. So do
  panics and every request that ends with status 500. What users cause (a duplicate, a malformed id, a request given up) is
  not emailed. The same error is emailed once per 15 minutes with how often it happened, and at most 20 emails go out per
  hour. Sending happens in the background and never slows a request down.
- **Variants are products.** A product with variants is a parent (`has_variants`): it is not sold, its stock is the sum and
  its price the lowest of its variants. Each variant is a row of `products` with a `parent_id`, copies the shared
  attributes of its parent and has its own SKU, barcode, prices and stock. A product with stock, or used in a recipe,
  cannot become a parent; a variant that records use can be switched off (`is_available`), not removed. In an import, a
  row with `parent_sku` and `variant_name` adds a variant to the product with that SKU, which must come first.
- **Barcodes:** a product or variant without one gets the next EAN-13 starting with `200`, a range GS1 keeps for use inside
  a shop. Manufacturers' barcodes are stored as scanned. A barcode is unique in the store.
- **Background jobs** (stock recalculation, daily sales rebuild, invitations) are rows of the `jobs`
  table; Kafka tells the server which one to run. See [Background jobs](#background-jobs).

### Endpoints beyond the back-office contract

| Endpoint | For |
|---|---|
| `POST /auth/register` | sign-up of a new store (owner, head office, defaults); only with `REGISTRATION_ENABLED=1` |
| `POST /sales`, `POST /sales/{id}/returns` | cashier app: record a sale / a customer return |
| `POST /shifts`, `POST /shifts/{id}/close` | cashier app: open and close a cash-drawer shift |
| `POST /shifts/{id}/expenses`, `DELETE /shifts/{id}/expenses/{expense_id}` | cashier app: expenses paid from the drawer |
| `GET /sync`, `POST /sync` | cashier app: work offline and sync |

`POST /sales` accepts `items[{product_id, quantity, variant_name?, unit_price?, discount_amount?}]`, `payment_method`,
`paid_amount`, `discount_total`, `tax_id`, `fee_ids`, `shift_id`, `label`, `note`, and optionally `created_at` and
`receipt_number`. It works the prices out on the server, for a client that is online.

## Logging

The server writes one JSON object per line to stdout, with `topic` (`lestari-service-log`) and `service` on each.

- **Requests:** method, path, query, route, status, latency, lengths, user agent and client IP; `id` is the `request_id` of
  the answer. Status 4xx is level `WARN`, 5xx is `ERROR`. Bodies and headers are not logged, nor are `/healthz` and
  `/uploads/…`.
- **Errors:** `context` and `scope` name the function and the call that failed; `func`, `file` and `line` say where. An
  error is logged once: `helper.Capture` logs it where it happens and `helper.Unexpected` marks it, so `helper.LogError` in
  the controller doesn't log it again.

## Background jobs

`services.JobService` runs them. A service registers a handler for a kind of job (`Handle`) and starts jobs with
`StartJob`, which stores the row; the server then publishes its id. The handler works in the transaction that also marks the job as
completed, so its database changes happen once, even when Kafka hands the job out again. An email may be sent twice if
the server stops right after sending it.

| Topic | Carries |
|---|---|
| `lestari-job` | new jobs |
| `lestari-job-retry-1` … `-4` | jobs that failed 1 to 4 times, run again after 10 s, 40 s, 1 min 30 s and 2 min 40 s |
| `lestari-job-dead` | jobs that failed 5 times. They are marked `failed` in the table and reported; nothing consumes this topic |

The server creates the topics when it starts, if the brokers allow that (`auto.create.topics.enable`, on by default).
Otherwise create them first.

- **`KAFKA_CONSUMER=group`**: consumer group `lestari`. Each partition goes to one server, which runs its jobs one by one.
- **`KAFKA_CONSUMER=share`**: share group `lestari-share`, for Kafka 4.2 or later with `share.version` 1 or higher. Servers
  run `KAFKA_SHARE_WORKERS` jobs at once, however many partitions there are.
- **Kafka is down**, crashes or isn't there yet when the server starts: the API keeps working and requests don't wait for
  it. See [below](#when-kafka-is-down).
- **The server stops during a job**: the job runs again about two minutes later at the earliest, when its lock is too old.
- **`JOB_QUEUE_DRIVER=postgres`**: the server looks for due jobs in the table every second, with the same retries. Before
  switching between the two, let the queued jobs finish: `SELECT count(*) FROM jobs WHERE status IN ('queued', 'running')`.

`lestari seed`, `routes` and `migration` don't need Kafka.

### When Kafka is down

The table `jobs` is the outbox of Kafka. A request only stores its job there; the server then publishes it and sets
`published_at` once the brokers confirm that all in-sync replicas have it. Until then the job stays in PostgreSQL.

| What fails | What happens |
|---|---|
| Kafka is down, or crashes before it has the message | The job stays unpublished. The server tries every 5 seconds and publishes the waiting jobs, oldest first, once Kafka is back |
| Kafka has the message but crashes before confirming it | The job is published again. The second message does nothing |
| The server stops before publishing | Any server publishes the job |
| A failed job can't reach its retry topic | It is published again when its next attempt is due |
| Kafka comes back without its data | The server connects again and creates the topics. Jobs that Kafka had confirmed are published again 10 minutes after they were due |

So a message arrives **at least once**, and its job takes effect **once**: a server claims the job's row before running it,
and the job's changes are committed together with its completion, only while that server still holds the claim. A server
frozen for more than two minutes loses the job to another one, and its changes are rolled back. What leaves the database
is the exception: an invitation email may be sent twice.

An outage is reported once, not once per job. To see what is waiting:
`SELECT count(*) FROM jobs WHERE status = 'queued' AND published_at IS NULL`.

## Tests

```bash
make test                         # unit tests (route coverage of the client contract)
make test-integration             # + integration tests against PostgreSQL 18 (needs uuidv7())
make lint                         # go vet + staticcheck (all checks) + golangci-lint (.golangci.yml)
```

The integration suite (`TEST_DATABASE_URL`, with branches switched on) migrates a database, seeds the demo store through the API, then:
calls every GET endpoint (lists, details, reports, PDF/XLSX/CSV downloads) with real ids, writes every settings page
and every editable record back unchanged, and runs the main workflows (wholesale pricing, oversell refusal, stock
adjustment and opname, stock edits beside sales, returns, transfer with confirmation, separate prices and stock per branch,
offline sync sent twice, every endpoint as a cashier, uploads, error envelopes, UUID v7 ids and malformed-id handling, base64 passwords, and messages,
notifications and files in Bahasa Indonesia via `Accept-Language` or the display setting).

`router/testdata/endpoints.txt` is the client's endpoint list; refresh it when the client changes
(`node tools/generate-endpoints.js` in the client repo, then list `METHOD path` lines).

## Data

- Regions: all Indonesian provinces and a starter set of cities/regencies (`0002_regions.sql`); load the full
  regency list for production.

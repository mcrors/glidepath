# Glidepath LLD

This document records the low-level design for Glidepath. It follows the [PRD](PRD.md) and the [HDD](HDD.md). The [LLD to-do](LLD-todo.md) tracks which items are decided.

## Money and price representation

All money values use one Go type: `type Money int64`. The unit is 1/10,000 EUR, which is 4 decimal places. Amounts, fees, prices per unit, values and gains all use this type.

| Value | Stored integer |
| --- | --- |
| €1,000.00 | 10000000 |
| €1.50 | 15000 |
| €98.4567 | 984567 |

- **Why not cents.** Prices per unit from DEGIRO and EODHD can have more than 2 decimal places. A cent integer cannot hold them.
- **Why not float64.** Floating-point rounding breaks exact checks, such as "the leftover covers one unit".
- **Why not a decimal library.** A library adds a dependency and needs TEXT storage in SQLite. 4 decimal places are sufficient for this data.
- **Storage.** SQLite stores each money value as an INTEGER column.
- **Conversion.** The web layer parses user input such as "98.4567" into `Money`. It formats `Money` as euros for display. The domain never converts to or from strings.

## Date and time zone handling

Purchases and prices use calendar dates. A date has a year, a month and a day. It has no time of day and no time zone.

- **Go type.** A small `Date` type holds the year, the month and the day. A time zone shift cannot move a date to the next or previous day.
- **Storage.** SQLite stores each date as TEXT in `YYYY-MM-DD` format. This format sorts correctly as a string.
- **"Today".** The app calculates "today" in the `Europe/Berlin` time zone, because Xetra closes in that zone. "Today" sets the last day on the value chart and the last date that the fetcher requests.
- **Domain.** The domain functions receive "today" as an argument. They do not read the clock, so tests can fix the date.

## Data model and SQLite schema

The schema has four tables, one for each PRD concept. Money columns are INTEGER in units of 1/10,000 EUR. Date columns are TEXT in `YYYY-MM-DD` format.

```sql
CREATE TABLE categories (
  id         INTEGER PRIMARY KEY,
  name       TEXT    NOT NULL UNIQUE,
  target_bp  INTEGER NOT NULL CHECK (target_bp BETWEEN 0 AND 10000)
);

CREATE TABLE etfs (
  id           INTEGER PRIMARY KEY,
  ticker       TEXT    NOT NULL,
  name         TEXT    NOT NULL,
  exchange     TEXT    NOT NULL,           -- e.g. 'XETRA'
  category_id  INTEGER NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
  is_default   INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  UNIQUE (ticker, exchange)
);
CREATE UNIQUE INDEX etfs_one_default ON etfs(category_id) WHERE is_default = 1;

CREATE TABLE purchases (
  id      INTEGER PRIMARY KEY,
  etf_id  INTEGER NOT NULL REFERENCES etfs(id) ON DELETE RESTRICT,
  date    TEXT    NOT NULL,
  units   INTEGER NOT NULL CHECK (units > 0),
  price   INTEGER NOT NULL CHECK (price > 0),
  fee     INTEGER NOT NULL DEFAULT 0 CHECK (fee >= 0)
);
CREATE INDEX purchases_etf_date ON purchases(etf_id, date);

CREATE TABLE prices (
  etf_id  INTEGER NOT NULL REFERENCES etfs(id) ON DELETE CASCADE,
  date    TEXT    NOT NULL,
  close   INTEGER NOT NULL CHECK (close > 0),
  PRIMARY KEY (etf_id, date)
) WITHOUT ROWID;
```

The schema enforces these PRD rules:

- **Category targets.** Targets are basis points, so 60% is 6000. The app checks that the targets total 10000. A database constraint cannot check a total across rows.
- **Category delete.** `ON DELETE RESTRICT` blocks the delete of a category that still holds ETFs.
- **One default per category.** The partial unique index allows a maximum of one default ETF in each category. To set a new default, the store clears the old flag and sets the new flag in one transaction. The spread checks that each category has a default.
- **Whole units.** `units` is an INTEGER greater than zero.
- **Opening purchases.** An opening purchase is an ordinary row. The table has no flag for it.
- **Latest price date.** The app reads the latest price date with `MAX(date)` from `prices`. No status table is necessary.

## SQLite driver

The app uses `modernc.org/sqlite`. This driver is SQLite translated to pure Go.

- **Why.** The driver needs no cgo. A cross-compile such as `GOOS=linux GOARCH=arm64 go build` works without a C toolchain. The result is a static binary that runs in a `scratch` or distroless image.
- **Trade-off.** It is slower than `mattn/go-sqlite3`, which wraps the C library. The difference does not matter for one user and a few thousand rows.

The app sets these pragmas on each connection:

| Pragma | Value | Reason |
| --- | --- | --- |
| `foreign_keys` | `ON` | SQLite does not enforce `REFERENCES` clauses without it. |
| `journal_mode` | `WAL` | The fetcher can write while a page reads. |
| `busy_timeout` | `5000` | A write waits up to 5 seconds for a lock and does not fail immediately. |

The DSN sets the pragmas with `_pragma` parameters, so each new connection in the pool gets them. The DSN also sets `_txlock=immediate`:

- **Effect.** Each transaction takes the write lock at `BEGIN`, not at its first write.
- **Reason.** In the default deferred mode, a transaction that reads and then writes can fail with `SQLITE_BUSY` at once, if another connection writes in between. `busy_timeout` does not help in that case. With `immediate`, the transaction waits for the lock at `BEGIN`, and `busy_timeout` applies.
- **Cost.** A read-only transaction also takes the write lock. The store uses transactions for writes only, so this cost does not apply.

## Query layer

The store uses plain `database/sql` with hand-written SQL. The app has no ORM and no code generator.

- **Practice.** The code uses the standard library directly, with `QueryContext`, `rows.Scan` and transactions. This serves the HDD goal to practise Go.
- **Size.** The app needs about 20 queries. A generator such as `sqlc` saves little work at this size and adds a build step.
- **Custom types.** `Money` and `Date` implement `sql.Scanner` and `driver.Valuer`. The store reads and writes them directly, with no conversion code in each query.

## Migrations

A small custom runner applies schema changes. The app does not use a migration library.

1. Numbered SQL files, such as `001_init.sql`, go in a `migrations/` folder. `embed` puts them in the binary.
2. At startup, the runner reads `PRAGMA user_version` from the SQLite file. SQLite keeps this integer in the file header for applications to use.
3. The runner applies each file with a number higher than `user_version`, in order.
4. Each file runs in its own transaction, together with the update of `user_version`.

Migrations go forward only. The app has no "down" scripts. To undo a change, restore the homelab backup or write a new migration.

A library such as `goose` adds down migrations, Go-code migrations and a CLI. Glidepath needs none of these.

## Go package layout

```
glidepath/
  cmd/glidepath/main.go     config, wiring, starts the server and the fetcher
  internal/
    value/                  Money and Date: parse, format, Scanner/Valuer
    domain/                 Category, ETF, Purchase, Price types; spread; performance; value series
    store/                  SQLite store, migration runner
      migrations/           001_init.sql, ...
    prices/                 Source interface, EODHD client, daily fetcher
    web/                    handlers, routes
      templates/            html/template files (embedded)
      static/               built CSS, JS libraries (embedded)
  go.mod
```

Dependency rules:

- `domain` imports `value` only. It has no SQL, HTTP or clock code.
- `store`, `prices` and `web` import `domain` and `value`. None of these three imports another of the three.
- `main.go` is the only place that connects the packages to each other.

`Money` and `Date` are in a separate `value` package. Their Scanner and Valuer methods import `database/sql/driver`, and the separate package keeps that import out of `domain`.

All packages are under `internal/`, so no other Go module can import them.

## Domain: spread

The spread answers the question "I have this amount to invest. How many units of each ETF do I buy?" It spreads new money across the categories that are below target, with buys only. The PRD "Calculations" section gives the steps and a worked example.

### Signature and inputs

`Spread` receives plain data and returns plain data. It does not call the store.

```go
package domain

type Category struct {
    ID       int64
    Name     string
    TargetBP int64 // basis points, 6000 = 60%
}

type ETF struct {
    ID         int64
    Ticker     string
    Name       string
    Exchange   string // EODHD exchange code, such as "XETRA"
    CategoryID int64
    IsDefault  bool
}

type Price struct {
    Date  value.Date
    Close value.Money
}

type SpreadLine struct {
    CategoryID int64
    ETFID      int64
    Units      int64
    Price      Price       // the close used, with its date (US4)
    Cost       value.Money // Units × Price.Close
}

type SpreadResult struct {
    Lines    []SpreadLine // one line for each category, units can be 0
    Leftover value.Money
    Warnings []string     // for example "amount buys no units"
}

func Spread(
    amount     value.Money,
    categories []Category,
    etfs       []ETF,
    units      map[int64]int64, // ETF ID → units held today
    latest     map[int64]Price, // ETF ID → latest stored price
) (SpreadResult, error)
```

- **Current value.** `Spread` calculates the current value of each category from `units` and `latest`. The calculation includes all ETFs in the category, not only the default. Performance uses the same helper.
- **Caller.** The web handler loads the four inputs from the store and calls `Spread`. The PRD worked example is a table test that builds these inputs directly.
- **Warning and error.** A warning is part of a valid result, and the page shows it next to the numbers. An `error` means that the function cannot calculate a spread.

### Leftover pass: order of categories

PRD step 7 buys one more unit at a time in the category "furthest below target". "Furthest" means the largest EUR gap, which is the target value minus the current value.

- The percentage-point gap gives the same order, because it is the EUR gap divided by the new total.
- The relative gap (EUR gap divided by target value) is not used. Step 5 splits the money by EUR gaps, so the leftover pass uses the same measure.
- The function calculates the gaps again after each unit, with the units bought so far included.
- If two categories have the same gap, the category with the lower ID goes first. This makes the result repeatable in tests.

This rule sets the order only. It does not change how much cash stays unspent.

### Leftover pass: which categories can get a unit

The PRD text stops the pass when the leftover does not cover a unit in the top category. Glidepath extends this rule, so that less cash stays unspent.

1. Sort the categories with a gap greater than zero by the order in the previous section.
2. Buy one unit of the default ETF in the first category whose unit price the leftover covers.
3. Calculate the gaps again and go back to step 1.
4. Stop when no category with a gap greater than zero has a unit that the leftover covers.

- **Categories above target.** The pass never buys into a category with a gap of zero or less. This keeps new money away from categories that are already above target.
- **Overshoot.** One unit can take a category slightly above its target. This is acceptable, because the category was below target before the buy.

Example: €60 is left. Bonds have the largest gap, and a bond unit costs €110. Small cap is also below target, and a small-cap unit costs €40. The pass buys 1 small-cap unit, and €20 stays as cash.

### Fees

The spread ignores DEGIRO order fees in v1. The spread can spend the full amount on units, so the units plus the fees can be more than the amount.

- **Reason.** The app has no data to predict a fee. The fee depends on the DEGIRO tariff, the exchange and the ETF, and it can change.
- **Note on the page.** The spread page shows this text under the amount field: "Fees are not included. Leave room for DEGIRO order fees."
- **Performance.** Fees still count in "paid in", as the PRD defines.

A later version can add a fee-aware spread.

### Errors and warnings

`Spread` returns an error when it cannot calculate a valid result. It collects all problems and returns them together in one error. The web layer shows each problem with a link to the page that fixes it.

| Error case | Reason |
| --- | --- |
| The amount is zero or less | No money to spread. |
| The targets do not total 100% | The PRD makes the spread unavailable until they do. |
| A category with a target above 0% has no default ETF | No ETF to buy in that category. |
| A default ETF has no stored price | No price to calculate units. |
| An ETF with units held has no stored price | The current value of its category is unknown. |

- **0% category.** A category with a 0% target and no ETFs is not an error. The spread skips it.
- **Warning.** If the amount buys no units, the result shows zero units, the full amount as leftover, and a warning. The PRD requires this.
- **All gaps zero or less.** This case cannot occur. The gaps always total the amount, so at least one gap is greater than zero.

## Domain: performance

Performance (US5) shows paid in, current value and gain for the total, for each category and for each ETF. It also shows the current allocation % against the target % for each category.

```go
type Purchase struct {
    ID    int64
    ETFID int64
    Date  value.Date
    Units int64
    Price value.Money // price per unit
    Fee   value.Money
}

type Figures struct {
    PaidIn    value.Money // Σ (units × price + fee)
    Value     value.Money // units held × latest close
    Gain      value.Money // Value − PaidIn
    GainBP    int64       // Gain ÷ PaidIn, in basis points: −25 = −0.25%
    HasGainBP bool        // false when PaidIn is zero
}

type CategoryPerformance struct {
    CategoryID    int64
    Figures
    AllocationBP  int64 // Value ÷ total value
    HasAllocation bool  // false when the total value is zero
    TargetBP      int64
}

type ETFPerformance struct {
    ETFID int64
    Units int64
    Price Price // latest close and its date
    Figures
}

type Performance struct {
    Total      Figures
    Categories []CategoryPerformance
    ETFs       []ETFPerformance
}

func CalcPerformance(
    categories []Category,
    etfs       []ETF,
    purchases  []Purchase,
    latest     map[int64]Price,
) (Performance, error)
```

- **Value.** The value uses the latest stored close for each ETF, not a price for "today". The page shows the price date next to each ETF.
- **Percentages.** Gain % and allocation % are basis points, as targets are. The page shows them with 2 decimals, for example −0.25%. Division rounds half away from zero.
- **Paid in of zero.** Gain % has no meaning when paid in is zero. `HasGainBP` is false, and the page shows "–". With a total value of zero, `HasAllocation` is false for the same reason.
- **Error.** An ETF with units held and no stored price gives a `*PerformanceError` with the IDs of those ETFs. The value is unknown without a price.
- **Test.** The PRD September example is a unit test: paid in €200, value €199.50, gain −€0.50, gain % −25 bp.

## Domain: value over time

The chart (US6) plots two lines for each day, from the first purchase to today. One line is the portfolio value. The other line is the cumulative paid in.

```go
type SeriesPoint struct {
    Date   value.Date
    Value  value.Money
    PaidIn value.Money
}

func ValueSeries(
    purchases []Purchase,
    prices    map[int64][]Price, // ETF ID → closes, sorted by date
    today     value.Date,
) []SeriesPoint
```

- **Every day.** The series has one point for each calendar day, weekends and holidays included. A day with no close uses the most recent earlier close, as the PRD requires.
- **Fallback to the purchase price.** On some days an ETF has units held but no earlier close, for example for a purchase dated before the first stored price. On these days, the function uses the price per unit of the most recent purchase of that ETF. This also covers a gap in the EODHD history.
- **No error.** An ETF always has a purchase before it has units, and a purchase always has a price. The function can always find a price.
- **Method.** The function walks forward one day at a time. It keeps one position in each sorted price list and moves it forward. It does not search the full list for each day.
- **"Today".** The caller passes "today" in `Europe/Berlin`.

## Store

The store is a concrete type, `*store.Store`. The store package defines no Go interface. A consumer defines an interface only if it needs one. Handler tests use a real SQLite file in a temp folder, which also tests the SQL.

```go
func Open(path string) (*Store, error) // opens, sets pragmas, runs migrations

// Categories
ListCategories(ctx) ([]domain.Category, error)
CreateCategory(ctx, name string, targetBP int64) (int64, error)
UpdateCategory(ctx, domain.Category) error
DeleteCategory(ctx, id int64) error            // ErrInUse if it holds ETFs

// ETFs
ListETFs(ctx) ([]domain.ETF, error)
CreateETF(ctx, domain.ETF) (int64, error)
UpdateETF(ctx, domain.ETF) error
SetDefaultETF(ctx, id int64) error              // one transaction: clear old, set new

// Purchases
ListPurchases(ctx) ([]domain.Purchase, error)   // sorted by date
CreatePurchase(ctx, domain.Purchase) (int64, error)
UpdatePurchase(ctx, domain.Purchase) error
DeletePurchase(ctx, id int64) error

// Prices
LatestPrices(ctx) (map[int64]domain.Price, error)
PriceHistory(ctx) (map[int64][]domain.Price, error)
PriceRange(ctx, etfID int64) (first, last value.Date, ok bool, err error)
SavePrices(ctx, etfID int64, []domain.Price) (int, error) // one transaction, keeps existing rows, returns new rows
```

- **Context.** Each method takes a `context.Context` first, so a closed browser request stops its query.
- **No calculations.** The store only reads and writes rows. The units held come from `domain`, which totals them from `ListPurchases`.
- **Named errors.** The store converts SQLite constraint errors into `ErrNotFound`, `ErrInUse` and `ErrDuplicate`. The web layer does not read SQLite error codes.
- **`SavePrices`.** It uses `INSERT ... ON CONFLICT DO NOTHING`. A fetch that runs again does not change prices that are already stored.

## Price source and EODHD client

The `prices` package defines the source interface, because the fetcher is the consumer. A change of provider touches this package only.

```go
package prices

type Symbol struct {
    Ticker   string // "VWCE"
    Exchange string // "XETRA"
}

type Source interface {
    ClosingPrices(ctx context.Context, s Symbol, from, to value.Date) ([]domain.Price, error)
}
```

The EODHD client implements `Source` with one HTTP call for each ETF:

```
GET https://eodhd.com/api/eod/VWCE.XETRA?from=2026-03-01&to=2026-12-29&fmt=json&api_token=KEY
```

- **Symbol.** The EODHD symbol is `ticker.exchange`. The `exchange` column in the `etfs` table holds the EODHD exchange code, such as `XETRA`.
- **One call for each ETF.** One call returns the full date range. With 5 ETFs, a run uses 5 of the 20 calls that the free plan allows each day.
- **Close field.** The client uses `close`, not `adjusted_close`. The PRD asks for the closing price, and `close` matches the price that DEGIRO shows. `adjusted_close` rewrites earlier prices after a distribution.
- **No float rounding.** The client decodes the price with `json.Number` and converts the text to `Money`. A conversion through `float64` can change the last digit.
- **Timeout.** The HTTP client has a 30-second timeout.
- **Unit tests.** The tests use `httptest.Server` with a saved EODHD response. They make no calls to the real API.
- **Test against the real API.** The URL format, the field names, the `XETRA` exchange code and the number format come from the EODHD documentation. Before the client is final, test it against the real API and compare one real response with these assumptions. Save that response as the test fixture.

## Price fetcher

The fetcher is one goroutine that `main.go` starts.

### Schedule

- The fetcher runs once at startup. A pod restart or a new deploy fills any gap immediately.
- After that, it runs each day at 22:00 `Europe/Berlin`. Xetra closes at 17:30, and EODHD publishes the close some hours later.
- Between runs, the goroutine waits on a `time.Timer` set to the next 22:00. It stops when the app shuts down.

### Date range for each ETF

The fetcher calculates `from` for each ETF with these rules, in this order:

1. If the ETF has a purchase dated before its earliest stored price, `from` is the date of its first purchase. This is the backfill. It also covers purchases entered after the first run. The check uses the first weekday on or after the purchase, because a weekend date has no price.
2. If the ETF has stored prices, `from` is the day after the latest stored price.
3. If the ETF has purchases but no stored prices, `from` is the date of its first purchase.
4. If the ETF has no prices and no purchases, `from` is today minus 30 days. A new default ETF then has a price for the spread before the first buy.

`to` is the expected close date: the latest date whose close can exist. Before the fetch time it is yesterday, and from the fetch time on it is today. A Saturday or a Sunday moves back to the Friday before. If `from` is after `to`, the fetcher skips the ETF and makes no call. So a restart during the day, or a run on a weekend, makes no call for an ETF that is up to date. `SavePrices` keeps existing rows, so an overlap with stored prices does no harm.

Xetra holidays are not in the rule. On a holiday, the fetcher makes one call that returns no rows.

### Failure handling

- The fetcher fetches each ETF separately. A failure for one ETF does not stop the others.
- Stored prices stay unchanged after a failure.
- The fetcher retries only the ETFs that failed, 1 hour later, a maximum of 3 times. With 5 ETFs, the worst case is 20 calls in one day, which is the free plan limit.
- The fetcher keeps the time and the error of the last run in memory. The UI shows the latest price date from the store, and the last error if there is one. A restart clears the error, and the startup run makes a new attempt.

### Backfill deadline

The EODHD free plan keeps one year of history. A run with the first purchase entered must happen within a year of it. The first purchase is dated 17 April 2026, and GP-16 stored its prices on 31 December 2026.

## Pages and routes

The app uses the standard library `net/http.ServeMux` with no router library. Since Go 1.22, it matches on methods and path values, such as `DELETE /purchases/{id}`.

| Page | Path | Stories |
| --- | --- | --- |
| Dashboard (home screen) | `/` | US5 performance, US6 chart, price status card |
| Spread | `/spread` | US4 |
| Purchases | `/purchases` | US3 |
| ETFs | `/etfs` | US2 |
| Categories | `/categories` | US1 |

```
GET    /                          dashboard
GET    /spread                    spread page
GET    /spread/result?amount=     spread result (partial)

GET    /purchases                 log and add form
POST   /purchases                 add
GET    /purchases/{id}/edit       row as form (partial)
GET    /purchases/{id}            row as text (partial, cancel)
PUT    /purchases/{id}            save
DELETE /purchases/{id}            delete

GET    /etfs                      list and add form
POST   /etfs                      add
GET    /etfs/{id}/edit            row as form (partial)
PUT    /etfs/{id}                 save
POST   /etfs/{id}/default         set as default

GET    /categories                list, add form, target total
POST   /categories                add
GET    /categories/{id}/edit      row as form (partial)
PUT    /categories/{id}           save
DELETE /categories/{id}           delete

GET    /healthz                   liveness and readiness
GET    /static/...                embedded CSS and JS
```

- **Same URL, two responses.** A request from htmx has the `HX-Request` header, and the handler returns only the partial. A normal request returns the full page.
- **No ETF delete.** The PRD has no story to delete an ETF, so there is no `DELETE /etfs/{id}`.
- **`PUT` and `DELETE`.** htmx sends these methods with `hx-put` and `hx-delete`. The forms need no method-override field.

## htmx partial updates

The app uses htmx 2. It does not use Alpine.js. The behaviours below need only htmx. Alpine.js can come later if a dropdown or a modal needs it.

### Spread as you type

```html
<input name="amount" hx-get="/spread/result"
       hx-trigger="input changed delay:300ms"
       hx-target="#spread-result">
```

The request goes 300 ms after the last key press. An amount that is not valid returns a short message in the same block.

### Inline edit and delete on a table row

This pattern applies to purchases, ETFs and categories.

- **Edit.** `hx-get="/purchases/{id}/edit"` replaces the row with a form row (`hx-swap="outerHTML"`).
- **Save.** `PUT` returns the row as text.
- **Cancel.** `GET /purchases/{id}` returns the row as text with no change.
- **Delete.** `hx-delete` uses `hx-confirm="Delete this purchase?"`. After the delete, the server returns an empty body, and the row disappears.

### Changes that affect more than one row

- **Add a row.** `POST` returns the full table body, so the new row appears in the correct sort order.
- **Set a default ETF.** The old default changes too, so `POST /etfs/{id}/default` returns the full table body.
- **Target total warning.** A category save, add or delete changes the total. The response includes the warning banner as an out-of-band swap (`hx-swap-oob`).

## Validation and error display

The web layer validates each form before it calls the domain or the store. The database CHECK constraints are a second line of defence only.

| Field | Rule |
| --- | --- |
| Amount, price per unit | Greater than 0. Maximum 4 decimals. |
| Fee | 0 or more. Maximum 4 decimals. |
| Units | Whole number greater than 0. |
| Date | `YYYY-MM-DD`. Not after today. |
| Target % | 0 to 100. Maximum 2 decimals. |
| Name, ticker, exchange | Not empty. The app changes ticker and exchange to upper case. |

- **Decimal input.** The app accepts a comma or a point as the decimal mark, so `98,45` and `98.45` give the same value. It rejects input with two marks, such as `1.000,50` or `1,000.50`. It reads `1.000` as one euro, because a rule that rejects it also rejects a valid price with 3 decimals, such as `98.456`.
- **Field errors.** The server returns the form again with the values that the owner typed, and a message under each field that is wrong. The status is `422`. By default, htmx 2 does not swap a `4xx` response, so the app sets `htmx.config.responseHandling` to swap `422`.
- **Store errors.** The handler converts named store errors into plain messages. `ErrInUse` gives "This category still holds ETFs". `ErrDuplicate` gives "An ETF with this ticker and exchange already exists".
- **Unexpected errors.** The handler logs the error and returns `500` with a short message. The header `HX-Retarget: #flash` sends the message to one banner at the top of each page. The row stays as it was.

## CSS build

The build needs no Node and no npm.

- **Tailwind.** The Tailwind v4 standalone CLI is one binary for each platform. The `Makefile` downloads a pinned version into `bin/`, which git ignores.
- **daisyUI.** daisyUI 5 is a Tailwind v4 plugin. The repo commits its two files, `daisyui.mjs` and `daisyui-theme.mjs`, at a pinned version. The input CSS loads them with `@plugin`.
- **Input.** `web/styles/input.css` holds the Tailwind and daisyUI setup. Tailwind scans `internal/web/templates/` for class names.
- **Output.** `internal/web/static/app.css`. Git ignores this file, so it cannot get out of step with the templates.
- **Theme.** daisyUI gives a light and a dark theme. The page follows the system setting through `prefers-color-scheme`.
- **htmx.** The repo commits a pinned copy of `htmx.min.js` in `internal/web/static/`. The app loads nothing from a CDN.

| Make target | Action |
| --- | --- |
| `make css` | Builds `app.css`. |
| `make build` | Runs `make css`, then `go build`. |
| `make dev` | Runs Tailwind in watch mode next to the app. |

`go:embed` fails when `app.css` does not exist. On a fresh clone, run `make css` before `go build`. The README states this. The Dockerfile runs the same `make css` step.

## Chart

The value chart (US6) uses Apache ECharts.

- **Time axis.** ECharts has a date axis built in. Chart.js needs a separate date adapter.
- **Zoom.** The `dataZoom` slider under the chart selects a period, such as the last 3 months.
- **Dark theme.** ECharts has a dark theme built in. The page selects it when the system setting is dark.
- **Tooltip.** One hover shows the date, the value and the paid in together.
- **Size.** `echarts.min.js` is about 1 MB. On the LAN, the browser loads it once and caches it. If size or speed becomes a problem, Chart.js is the fallback.

How the data gets to the chart:

1. The handler calls `ValueSeries` and converts each `Money` value to euros as a JSON number. The float is for display only.
2. The template puts the JSON in a `<script type="application/json" id="series">` tag. `html/template` escapes it.
3. `static/value-chart.js` reads the tag and draws the chart.

The repo commits a pinned copy of `echarts.min.js` in `internal/web/static/`.

## Configuration and secrets

The app reads environment variables only. It has no config file and no config library. `main.go` reads the variables with `os.Getenv` at startup.

| Variable | Default | Purpose |
| --- | --- | --- |
| `GLIDEPATH_ADDR` | `:8080` | Listen address |
| `GLIDEPATH_DB_PATH` | `/data/glidepath.db` | SQLite file on the persistent volume |
| `GLIDEPATH_EODHD_API_KEY` | none | EODHD key |
| `GLIDEPATH_TZ` | `Europe/Berlin` | Time zone for "today" |
| `GLIDEPATH_FETCH_TIME` | `22:00` | Daily fetch time |
| `GLIDEPATH_LOG_LEVEL` | `info` | Log level: `debug`, `info`, `warn` or `error` |

- **Missing API key.** The app starts, but the fetcher does not run. The dashboard shows "Price fetch is off: no EODHD API key". The app can run on a laptop without a key.
- **Value that is not valid.** The app stops at startup with a clear message. It does not fall back to the default.
- **Secret in k3s.** The API key is in a Kubernetes Secret. The Deployment passes it to the container as an environment variable.
- **Key in logs.** EODHD takes the key in the URL as `api_token=...`. A failed Go HTTP call puts the full URL in the error text. The EODHD client removes `api_token` from the error text before it returns the error.
- **Time zone data.** A `scratch` or distroless image has no time zone files. `main.go` imports `time/tzdata`, which puts the data in the binary. The binary grows by about 450 KB.

## Logging, health checks and shutdown

### Logging

- The app uses `log/slog` with the JSON handler. It writes to stdout, and k3s collects the output.
- `GLIDEPATH_LOG_LEVEL` sets the level. The default is `info`.
- A middleware logs each request with the method, the path, the status and the duration. It skips `/healthz` and `/static/`.
- The fetcher logs one line for each ETF in each run, with the ticker, `from`, `to`, the number of rows saved, and the error if there is one.

### Health check

- `GET /healthz` pings the database with a 1-second timeout. It returns `200` if the ping works and `503` if it fails.
- The Deployment uses `/healthz` for the liveness probe and the readiness probe.
- The fetcher status is not part of the health check. If EODHD is down, the pod must not restart. The dashboard shows the fetch error.

### Shutdown

When k3s stops the pod, it sends `SIGTERM`. `main.go` then does these steps:

1. Calls `http.Server.Shutdown` with a 10-second limit, so that requests in progress can finish.
2. Cancels the fetcher context. A fetch in progress stops, and the prices saved so far stay in the database.
3. Closes the database, which completes the WAL checkpoint.

## Test strategy

Tests use the standard `testing` package only. There is no assertion library and no mock library.

| Package | Method |
| --- | --- |
| `domain` | Table tests. The PRD worked examples are acceptance tests: the 60/15/25 spread and the September performance figures. Each spread, performance and series rule has its own case. |
| `domain` | Go fuzz tests (`go test -fuzz`) for `Spread`. The fuzzer makes random amounts, holdings and prices. The test checks the invariants below. |
| `value` | Table tests for the parse and format of `Money` and `Date`, comma and point input included. A fuzz test checks that parse then format gives the same value back. |
| `store` | A real SQLite file in `t.TempDir()`. Tests run the migrations from an empty file, then check the constraints: one default for each category, the blocked category delete, and duplicate prices that the store ignores. |
| `prices` | The EODHD client runs against `httptest.Server` with the saved real response. The fetcher runs with a fake `Source` and a real store. |
| `web` | `httptest.NewRecorder` with a real store in a temp folder. Tests check the status code and key parts of the HTML, with and without the `HX-Request` header. There are no browser tests. |

Spread invariants for the fuzz test:

1. The total cost is never more than the amount.
2. No category with a gap of zero or less at the start gets units.
3. At the end, the leftover is less than the unit price of each category that is still below target.

- **Clock.** The fetcher takes a `now func() time.Time` argument, so a test can set the time. The domain takes "today" as an argument.
- **Make target.** `make check` runs `go vet ./...` and `go test -race ./...`. The `-race` flag finds data races between the fetcher goroutine and the HTTP handlers.

## Container image and build

```dockerfile
# Stage 1: build
FROM --platform=$BUILDPLATFORM golang:<pinned> AS build
ARG TARGETARCH VERSION
WORKDIR /src
COPY . .
RUN make css
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" \
    -o /out/glidepath ./cmd/glidepath

# Stage 2: run
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/glidepath /glidepath
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/glidepath"]
```

- **Base image.** `distroless/static` has no shell and no package manager. It contains CA certificates, which the HTTPS call to EODHD needs. `scratch` does not have them.
- **Non-root.** The app runs as the `nonroot` user, UID 65532. The persistent volume must allow this user to write.
- **Cross-compile.** The build stage runs on the build platform and compiles for the target platform. `docker buildx` builds `amd64` and `arm64` images in one command.
- **Tailwind CLI.** `make css` downloads the Tailwind binary for the build platform, not for the target platform.
- **Version.** `make image` sets `VERSION` from `git describe --tags --always --dirty`. The app writes the version to the log at startup and shows it in the page footer.
- **Size.** The image is about 20 MB.

## k3s manifests

Plain YAML files in `deploy/`, with a `kustomization.yaml`. No Helm is necessary, because `kubectl` includes kustomize. The CI pipeline changes only the image, with `kubectl set image`. `make deploy` applies a change to the manifests with server-side apply and the live image tag, so it does not undo a CI deploy. The `newTag` in git is a fallback for the first deploy.

| File | Content |
| --- | --- |
| `namespace.yaml` | Namespace `glidepath`. Applied one time by hand, not through `kustomization.yaml`, so CI needs no cluster-wide rights. |
| `pvc.yaml` | 1 Gi volume, `ReadWriteOnce`, storage class `longhorn` |
| `deployment.yaml` | 1 replica, strategy `Recreate`, probes on `/healthz`, `fsGroup: 65532`, small CPU and memory limits |
| `service.yaml` | `ClusterIP` on port 80 to 8080 |
| `ingress.yaml` | Traefik, host `glidepath.houli.eu` |

- **Longhorn volume.** Longhorn replicates the volume across nodes, so the pod can move to a different node. The access mode stays `ReadWriteOnce`. SQLite needs a block device with correct file locks, and a `ReadWriteMany` volume uses NFS, which does not give them.
- **`Recreate`, not `RollingUpdate`.** A rolling update starts the new pod before it stops the old one. Two pods then use one SQLite file, and the fetcher runs twice. `Recreate` stops the old pod first. The app is down for a few seconds during a deploy.
- **Secret.** The repo does not contain the EODHD key. Create the Secret one time by hand with `kubectl create secret generic glidepath-eodhd --from-literal=api-key=...`. The Deployment refers to it by name.
- **Image.** The image is on Docker Hub as `docker.io/rhoulihan/glidepath:<version>`. The image contains no secrets, so a public repository is safe. The `images:` section of `kustomization.yaml` sets the registry in one line. A later move to a registry in the cluster changes that line only.

## Backup

The homelab already has a Longhorn recurring backup. It covers the Glidepath volume, so Glidepath has no backup code and no backup manifest.

- **Safe for SQLite.** A Longhorn backup starts from a snapshot of the full volume at one instant. The database file and its WAL file are on the same volume, so the snapshot holds both in the same state. To SQLite, this is the same as a power cut, and SQLite recovers all committed writes after a power cut.
- **Check.** After the first deploy, check that the Glidepath volume appears in the Longhorn backups.
- **Restore test.** Before you rely on the backups, do one restore test. Restore the latest backup to a new volume, start the app on it, and check that the dashboard shows the purchases.

## TLS

The cluster already has cert-manager. It issues certificates for other `houli.eu` apps, such as `homepage.houli.eu` and `grafana.houli.eu`, and Traefik serves them.

- The Glidepath Ingress copies the TLS setup of those apps. The exact annotations and `tls:` section come from their Ingress or IngressRoute resources.
- The app does not change. It serves plain HTTP on port 8080 inside the cluster, and Traefik serves HTTPS.
- After the first deploy, check that `https://glidepath.houli.eu` shows a valid certificate.

## Build order and milestones

The EODHD free plan loses the prices of the first purchase, dated 17 April 2026, in April 2027. The fetcher must run in the cluster, with the purchases entered, before then. This moves price fetch ahead of the PRD story order.

| # | Milestone | Content |
| --- | --- | --- |
| M1 | Walking skeleton on k3s | `go.mod`, `Makefile`, `value` package, migration runner, schema, config, `/healthz`, an empty dashboard page. Dockerfile, manifests, Longhorn volume, TLS. |
| M2 | Prices | EODHD client tested against the real API, fetcher, price status card on the dashboard. |
| M3 | Data entry | US1 categories, US2 ETFs, US3 purchases. The owner enters the holdings, and the fetcher does the backfill. |
| M4 | Spread | Domain `Spread` with tests, then US4. |
| M5 | Performance | Domain `CalcPerformance` with tests, then US5. |
| M6 | Value over time | Domain `ValueSeries` with tests, then US6 and the chart. |

- **M1 first.** The first deploy has the most unknowns: the image, Longhorn, Traefik and cert-manager. After M1, each milestone is only a new deploy.
- **M2 and M3 before the calculations.** After M3, the prices back to the first purchase are in the database, and the deadline no longer applies.
- **Target date.** M3 ends by 1 Feb 2027. This gives one month of margin if the EODHD API does not behave as this document expects.

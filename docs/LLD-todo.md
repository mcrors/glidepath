# Glidepath LLD to-do

Track of the low-level design items. We discuss one item at a time. Record each decision here in one line, then write the full text in the LLD.

| # | Item | Status | Decision |
| --- | --- | --- | --- |
| 1 | Money and price representation | Decided | `int64` in units of 1/10,000 EUR for all amounts, fees and prices |
| 2 | Date and time zone handling | Decided | Calendar dates as `YYYY-MM-DD` TEXT; "today" in `Europe/Berlin` |
| 3 | Data model and SQLite schema | Decided | Four tables: categories, etfs, purchases, prices. Targets in basis points |
| 4a | SQLite driver | Decided | `modernc.org/sqlite` (pure Go, no cgo); pragmas foreign_keys, WAL, busy_timeout |
| 4b | Query layer | Decided | Plain `database/sql`, hand-written SQL; `Money` and `Date` implement Scanner/Valuer |
| 4c | Migration tool | Decided | Custom runner: embedded numbered SQL files, `PRAGMA user_version`, forward only |
| 5 | Go package layout | Decided | `cmd/glidepath` + `internal/{value,domain,store,prices,web}`; domain imports value only |
| 6a | Spread: function signature and inputs | Decided | `Spread(amount, categories, etfs, units, latest) (SpreadResult, error)`; pure, no store calls |
| 6b | Spread: meaning of "furthest below target" | Decided | Largest EUR gap, calculated again after each unit; ties go to the lower category ID |
| 6c | Spread: which categories the leftover pass can use | Decided | Rule B: first category in gap order with gap > 0 whose unit fits; stop when none fits |
| 6d | Spread: fees | Decided | v1 ignores fees; spread page shows a note to leave room for DEGIRO order fees |
| 6e | Spread: error cases (no default, no price, targets not 100%) | Decided | 5 error cases, all returned together; "buys no units" is a warning |
| 7a | Domain: performance (current figures) | Decided | `CalcPerformance(categories, etfs, purchases, latest)`; percentages in basis points; "–" when paid in is 0 |
| 7b | Domain: value-over-time series | Decided | `ValueSeries(purchases, prices, today)`; every calendar day; carry last close; fall back to purchase price; no error |
| 8 | Store interface | Decided | Concrete `*store.Store`, no interface; ctx on every method; named errors; tests use real SQLite |
| 9 | Price source interface and EODHD client | Decided | `prices.Source` with `ClosingPrices(ctx, symbol, from, to)`; EODHD `/api/eod`, `close` field, `json.Number` |
| 10 | Fetcher schedule, backfill and failure handling | Decided | Startup + 22:00 Berlin daily; backfill from first purchase when earlier than stored prices; 3 hourly retries for failed ETFs |
| 11a | Pages and routes | Decided | Stdlib `ServeMux` (Go 1.22 patterns); 5 pages: dashboard `/`, spread, purchases, ETFs, categories |
| 11b | htmx partial updates | Decided | htmx 2, no Alpine.js; spread on input (300 ms delay); inline row edit; full table body on add; OOB target banner |
| 12 | Validation and error display | Decided | Web layer validates; comma or point decimal mark; 422 + form with messages; `HX-Retarget: #flash` for 500 |
| 13a | CSS build: Tailwind and daisyUI | Decided | Tailwind v4 standalone CLI + daisyUI 5 `.mjs` files; `make css`; built CSS not committed; htmx vendored |
| 13b | Chart library | Decided | Apache ECharts, vendored; series as JSON in a script tag; revisit if size or speed is a problem |
| 14 | Configuration and secrets (EODHD API key) | Decided | Env vars only (`GLIDEPATH_*`); no key = fetcher off; fail fast on bad values; redact `api_token`; `time/tzdata` |
| 15 | Logging and health checks | Decided | `log/slog` JSON to stdout; `/healthz` pings DB (liveness + readiness); graceful shutdown on SIGTERM |
| 16 | Test strategy | Decided | Stdlib `testing` only; PRD examples as tests; fuzz `Spread` invariants; real SQLite in temp dir; `make check` with `-race` |
| 17 | Container image and build | Decided | Two-stage Dockerfile; distroless static nonroot; buildx amd64 + arm64; version from `git describe` |
| 18a | k3s manifests | Decided | Kustomize in `deploy/`; Longhorn RWO PVC; `Recreate`; Traefik ingress `glidepath.houli.eu`; Docker Hub image; Secret by hand |
| 18b | Backup | Decided | Existing Longhorn recurring backup covers the volume; no backup code in Glidepath |
| 18c | TLS for `glidepath.houli.eu` | Decided | Existing cert-manager and Traefik setup; copy the Ingress pattern from the other `houli.eu` apps |
| 19 | Build order and milestones | Decided | M1 skeleton on k3s, M2 prices, M3 data entry (by 1 Feb 2027), M4 spread, M5 performance, M6 chart |

## Tickets

Ticket files are in `docs/M<n>/GP-<n>-<short-name>.md`. The GP number continues across milestones. A branch name starts with the ticket ID.

When a ticket is complete, do these steps in the last commit of the ticket:

1. Set the `Status` field in the ticket to `Done`.
2. Rename the file with `git mv` to add `-DONE` before `.md`, for example `GP-1-go-module-and-value-DONE.md`.
3. Update the link in the table below.

To merge a complete ticket:

1. Push the ticket branch.
2. Merge it into `main` with `git merge --ff-only`, and push `main`.
3. Delete the branch, local and on GitHub. `main` keeps all its commits, and each commit message starts with the ticket ID.

| Ticket | Milestone | Title |
| --- | --- | --- |
| [GP-1](M1/GP-1-go-module-and-value-DONE.md) | M1 | Go module, Makefile and value package |
| [GP-2](M1/GP-2-store-and-migrations-DONE.md) | M1 | Store, migrations and schema |
| [GP-3](M1/GP-3-main-wiring-DONE.md) | M1 | Main wiring, health check and empty dashboard |
| [GP-4](M1/GP-4-container-image-DONE.md) | M1 | Container image |
| [GP-5](M1/GP-5-k3s-manifests-DONE.md) | M1 | k3s manifests |
| [GP-6](M1/GP-6-ci-cd-pipeline-DONE.md) | M1 | CI/CD pipeline in Jenkins |
| [GP-7](M1/GP-7-first-deploy-DONE.md) | M1 | First deploy to the homelab |
| [GP-08](M2/GP-08-domain-types-and-price-store-DONE.md) | M2 | Domain types and price store methods |
| [GP-09](M2/GP-09-eodhd-client-DONE.md) | M2 | EODHD client |
| [GP-10](M2/GP-10-fetcher-DONE.md) | M2 | Price fetcher |
| [GP-11](M2/GP-11-price-status-DONE.md) | M2 | Price status card |
| [GP-12](M3/GP-12-form-foundation-DONE.md) | M3 | Form foundation |
| [GP-13](M3/GP-13-categories-DONE.md) | M3 | Categories page (US1) |
| [GP-14](M3/GP-14-etfs-DONE.md) | M3 | ETFs page (US2) |
| [GP-15](M3/GP-15-purchases-DONE.md) | M3 | Purchases page (US3) |
| [GP-16](M3/GP-16-live-data-entry-DONE.md) | M3 | Live data entry and restore test |
| [GP-17](M3/GP-17-ticker-check-DONE.md) | M3 | Check the ticker with EODHD when an ETF is added |
| [GP-18](M4/GP-18-domain-spread-DONE.md) | M4 | Domain spread |
| [GP-19](M4/GP-19-spread-page-DONE.md) | M4 | Spread page (US4) |
| [GP-20](M4/GP-20-theme-DONE.md) | M4 | Theme shades and a light or dark mode button |
| [GP-21](M5/GP-21-domain-performance-DONE.md) | M5 | Domain performance |
| [GP-22](M5/GP-22-dashboard-performance-DONE.md) | M5 | Performance on the dashboard (US5) |
| [GP-23](M5/GP-23-fetch-expected-close-DONE.md) | M5 | Fetch only when a new close can exist |
| [GP-24](M6/GP-24-refetch-prices-DONE.md) | M6 | Refetch the prices of an ETF |
| [GP-25](M6/GP-25-domain-value-series.md) | M6 | Domain value series |
| [GP-26](M6/GP-26-dashboard-charts.md) | M6 | Dashboard tabs and the value chart (US6) |
| [GP-27](M6/GP-27-purchase-etf-select.md) | M6 | Show only the ticker in the ETF select of a purchase |
| [GP-28](M6/GP-28-favicon-and-homepage.md) | M6 | Favicon and a card on the homelab homepage |

## Later versions

- Fee-aware spread, for example a fixed fee for each order as a setting.
- Allocation pie charts on the dashboard: "Now" and "Target" next to each other, with a shared legend. CSS `conic-gradient`, or ECharts if tooltips are wanted.
- E2E test in Jenkins against the real EODHD API, after GP-6. It shares the one EODHD key with the live app, so keep it to 1 call for each run.

## To verify during the build

- ~~EODHD client: test against the real API.~~ Done in GP-09 on 2026-12-30: the URL format, the `date` and `close` fields, the `XETRA` exchange code and the plain decimal numbers match. The response is the fixture `internal/prices/testdata/eodhd_eod.json`.
- ~~Backup: check that the Glidepath volume appears in the Longhorn backups. Do one restore test at the end of M3, when the database holds the purchases: restore to a new volume, start the app on it, check the dashboard.~~ Done in GP-16 on 2027-01-02, after the infra project fixed a mergerfs fault on the NAS that hid new backup volumes from Longhorn.

- ~~TLS: copy the Ingress or IngressRoute pattern from `homepage.houli.eu` or `grafana.houli.eu`. Check that `https://glidepath.houli.eu` shows a valid certificate.~~ Done in GP-7 on 2026-12-31: Traefik serves the `houli-eu-wildcard` certificate by default, and `https://glidepath.houli.eu` shows it as valid.

## Placeholders to fill

None.

## Constraints to keep in view

- ~~The EODHD free plan keeps one year of history. The backfill to March 2026 must run before March 2027.~~ Done in GP-16 on 2026-12-31: the first purchase is dated 17 April 2026, and its prices are stored.
- The EODHD free plan allows 1 key and 20 calls a day. The live app, local dev work and any CI test share them. The live fetcher uses about 1 call for each ETF each day, plus retries. `make test-live` uses 1 call. A local run with ETFs in its database makes calls at startup; to run locally with no calls, start it with `GLIDEPATH_EODHD_API_KEY=` set to empty.

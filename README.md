# Glidepath

Glidepath tracks a passive ETF portfolio and tells you how to split each new contribution, so the portfolio moves toward its target allocation. It uses buys only, with whole units. It also logs each purchase and shows paid in against current value over time.

## Status

The design is complete. The code is not started. The next step is milestone M1, a walking skeleton on k3s. See [Build order and milestones](docs/LLD.md#build-order-and-milestones).

## Documents

| Document | Content |
| --- | --- |
| [PRD](docs/PRD.md) | What the app does: user stories and the spread and performance calculations |
| [HDD](docs/HDD.md) | High-level design: components, front end, storage, price data, deployment |
| [LLD](docs/LLD.md) | Low-level design: types, schema, functions, routes, build and deploy |
| [LLD to-do](docs/LLD-todo.md) | One line for each LLD decision, plus checks to do during the build |

## Stack

- One Go binary, with templates and static files embedded.
- SQLite through `modernc.org/sqlite`, which needs no cgo.
- Server-rendered HTML with htmx 2, Tailwind CSS and daisyUI. ECharts draws the value chart.
- Daily end-of-day prices from the EODHD free plan.
- One pod on the homelab k3s cluster, with a Longhorn volume, at `glidepath.houli.eu`.

## Build

The `Makefile` arrives with M1. The build needs Go and `make`. It does not need Node.

1. Run `make css`. This step builds `internal/web/static/app.css` with the Tailwind standalone CLI.
2. Run `make build`, or `go build ./cmd/glidepath`.

`go build` fails on a fresh clone until `make css` runs, because `go:embed` needs `app.css`. Git ignores this file.

`make check` runs `go vet` and the tests with the race detector.

## Configuration

The app reads environment variables only. `GLIDEPATH_EODHD_API_KEY` is the only one without a default. Without it, the app runs but does not fetch prices. See [Configuration and secrets](docs/LLD.md#configuration-and-secrets) for the full list.

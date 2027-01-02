# Glidepath

Glidepath tracks a passive ETF portfolio and tells you how to split each new contribution, so the portfolio moves toward its target allocation. It uses buys only, with whole units. It also logs each purchase and shows paid in against current value over time.

## Status

| Milestone | Content | Status |
| --- | --- | --- |
| M1 | Walking skeleton on k3s | Done. Live at `https://glidepath.houli.eu` since 31 Dec 2026. Jenkins tests every branch, and deploys each merge to `main`. |
| M2 | Prices from EODHD, fetcher, price status card | Done |
| M3 | Categories, ETFs and purchases pages, ticker check, live data entry | Done. The real holdings are live, and a Longhorn backup restores them. |
| M4 | Spread page | Done |
| M5 | Performance | Done |
| M6 | Price refetch, dashboard tabs, value chart | Next |

The ticket table in the [LLD to-do](docs/LLD-todo.md#tickets) lists each ticket. A ticket file that ends in `-DONE.md` is complete.

## Documents

| Document | Content |
| --- | --- |
| [PRD](docs/PRD.md) | What the app does: user stories and the spread and performance calculations |
| [HDD](docs/HDD.md) | High-level design: components, front end, storage, price data, deployment |
| [LLD](docs/LLD.md) | Low-level design: types, schema, functions, routes, build and deploy |
| [LLD to-do](docs/LLD-todo.md) | One line for each LLD decision, the ticket table, checks to do during the build, and constraints |
| `docs/M1/` to `docs/M6/` | One file for each ticket, grouped by milestone |

## Stack

- One Go binary, with templates and static files embedded.
- SQLite through `modernc.org/sqlite`, which needs no cgo.
- Server-rendered HTML with htmx 2, Tailwind CSS and daisyUI. ECharts draws the value chart.
- Daily end-of-day prices from the EODHD free plan.
- One pod on the homelab k3s cluster, with a Longhorn volume, at `glidepath.houli.eu`.

## Code layout

| Path | Content |
| --- | --- |
| `cmd/glidepath/` | `main.go` and the configuration |
| `internal/value/` | `Money` and `Date` |
| `internal/domain/` | Data types, and later the spread and performance calculations |
| `internal/store/` | SQLite store and migrations |
| `internal/prices/` | EODHD client and the daily fetcher |
| `internal/web/` | Handlers, templates and static files |
| `web/styles/` | Tailwind input and the daisyUI files |
| `deploy/` | k3s manifests |

## Requirements

- Go 1.27, `make` and `curl`. The build does not need Node.
- Docker with `buildx`, for the image only.
- `kubectl`, for the deploy only.

## Build and test

| Command | Action |
| --- | --- |
| `make build` | Builds the CSS, then `bin/glidepath`. The first run downloads the Tailwind CLI into `bin/`. |
| `make test` | Runs the tests. Use it during development. |
| `make check` | Runs `go vet` and the tests with the race detector. Run it before a commit. |
| `make css` | Builds `internal/web/static/app.css` only. |
| `make clean` | Removes `bin/` and the built CSS. |
| `make vendor` | Downloads the pinned daisyUI and htmx files again. Use it only to change a version. |

A plain `go build` fails on a fresh clone, because `go:embed` needs `app.css`. Run `make css` or `make build` first. Git ignores the built CSS.

## Local development

1. Copy `.env.example` to `.env`, and set `GLIDEPATH_EODHD_API_KEY`. Git and Docker ignore `.env`.
2. Run `make dev`, and open `http://localhost:8080`.

`make dev` uses the database `tmp/glidepath.db`. Tailwind rebuilds the CSS when a template changes, but the app embeds its files, so restart `make dev` to see a change.

The EODHD free plan allows one key and 20 calls a day, and the live app uses the same key. A local run uses calls in two ways:

- At startup, the fetcher makes 1 call for each ETF that needs prices.
- Each ETF that you add, or whose ticker or exchange you change, uses 1 call for the ticker check.

To run with no calls, start it with `GLIDEPATH_EODHD_API_KEY=` set to empty. Price fetch and the ticker check are then off.

`make test-live` calls the real EODHD API one time, to check the client. `make test-live UPDATE=1` also saves the response as the test fixture.

## Image and deploy

| Command | Action |
| --- | --- |
| `make image-local` | Builds the image for this machine and loads it into the local Docker. It pushes nothing. |
| `make image` | Builds `linux/amd64` and `linux/arm64` and pushes `docker.io/rhoulihan/glidepath:<commit>`. It refuses a working tree with uncommitted changes. |
| `make deploy` | Applies the manifests in `deploy/` with the image tag that runs now in the cluster. `make deploy DRY_RUN=1` only checks them on the server. |

The CI pipeline ([GP-6](docs/M1/GP-6-ci-cd-pipeline-DONE.md)) owns the image, and you own the manifests:

- **New image.** A merge to `main` builds and deploys it, with `kubectl set image`. To deploy by hand, for example when Jenkins is down, run `make image`, then `kubectl -n glidepath set image deployment/glidepath glidepath=docker.io/rhoulihan/glidepath:<commit>`.
- **Manifest change.** Run `make deploy`. It reads the live image from the cluster and applies the manifests with server-side apply, as the field manager `glidepath-make-deploy`. The image stays as CI set it.

Do not run `kubectl apply -k deploy/` yourself. The `newTag` in `deploy/kustomization.yaml` is only a fallback, and it is usually older than the live image:

| Command | Result |
| --- | --- |
| `make deploy` | The manifests change. The image stays the same. |
| `kubectl apply --server-side -k deploy/` | Fails with a conflict on the image if the tag in git is not the live tag. Nothing changes. |
| `kubectl apply -k deploy/` | The app rolls back to the tag in git. To recover, set the correct image again with `kubectl set image`. |

One-time setup of a new cluster, before the first deploy:

```
kubectl apply -f deploy/namespace.yaml
printf 'EODHD key: '; read -rs KEY; echo; printf %s "$KEY" | kubectl -n glidepath create secret generic glidepath-eodhd --from-file=api-key=/dev/stdin; unset KEY
kubectl apply -f deploy/ci/
kubectl apply -k deploy/
```

`make deploy` needs a running Deployment, so the first deploy uses `kubectl apply -k deploy/` with the tag in git.

[GP-7](docs/M1/GP-7-first-deploy-DONE.md) has the full steps and checks for the first deploy.

## Configuration

The app reads environment variables only. `GLIDEPATH_EODHD_API_KEY` is the only one without a default. Without it, the app runs but does not fetch prices. See [Configuration and secrets](docs/LLD.md#configuration-and-secrets) for the full list.

# GP-3 Main wiring, health check and empty dashboard

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Done |
| Branch | `GP-3-main-wiring` |
| Depends on | GP-1, GP-2 |

## Goal

Make a binary that starts, serves an empty dashboard with the final look, answers `/healthz`, and stops cleanly. After this ticket, the app runs on a laptop.

## Scope

### Configuration

- `main.go` reads the `GLIDEPATH_*` variables from the LLD table with `os.Getenv`.
- A value that is not valid stops the app at startup with a clear message.
- A missing `GLIDEPATH_EODHD_API_KEY` is not an error. The app logs one line that price fetch is off.
- `main.go` imports `time/tzdata`.
- `main.go` creates the parent folder of `GLIDEPATH_DB_PATH` with `os.MkdirAll` before it calls `store.Open`. SQLite creates the database file, but not its folder.

### Logging

- `log/slog` with the JSON handler to stdout, at the level from `GLIDEPATH_LOG_LEVEL`.
- The app logs the version and the config at startup. It does not log the API key.
- A middleware logs each request with the method, the path, the status and the duration. It skips `/healthz` and `/static/`.

### HTTP server

- `net/http.ServeMux` with these routes only:
  - `GET /`: the dashboard with a heading and an empty state, such as "No purchases yet".
  - `GET /healthz`: `Ping` with a 1-second timeout. `200` if it works, `503` if it fails.
  - `GET /static/`: the embedded static files.
- The handlers are in `internal/web`. `main.go` connects the store to them.

### Templates and static files

- A base layout in `internal/web/templates/` with a nav bar to the five pages, a `#flash` banner area, and a footer with the version. Only the dashboard link works in this ticket.
- `htmx.min.js`, pinned htmx 2 version, committed in `internal/web/static/`.
- The `version` variable in `main` is set with `-ldflags "-X main.version=..."`. The default is `dev`.

### CSS build

- `web/styles/input.css` with the Tailwind and daisyUI setup, and a light and a dark theme that follow `prefers-color-scheme`.
- `daisyui.mjs` and `daisyui-theme.mjs`, pinned daisyUI 5 version, committed in `web/styles/`.
- `make css`: downloads the pinned Tailwind v4 standalone CLI into `bin/` if it is not there, then builds `internal/web/static/app.css`. The target selects the binary for the current OS and CPU.
- `make build`: runs `make css`, then `go build -o bin/glidepath ./cmd/glidepath`.
- `make dev`: runs Tailwind in watch mode and the app together.
- `.gitignore` additions: `internal/web/static/app.css`.

### Shutdown

On `SIGTERM` or `SIGINT`, `main.go` does these steps:

1. Calls `http.Server.Shutdown` with a 10-second limit.
2. Closes the store.

GP-3 has no fetcher. M2 adds it, and also the step that cancels the fetcher context.

## Out of scope

- The fetcher and the price status on the dashboard. M2 adds them.
- The pages for spread, purchases, ETFs and categories.
- ECharts. M6 adds it.

## Acceptance criteria

1. `make test` and `make check` pass.
2. On a fresh clone, `make build` succeeds with no other step.
3. `GLIDEPATH_DB_PATH=./tmp/g.db ./bin/glidepath` starts, and `http://localhost:8080/` shows the dashboard with daisyUI styles.
4. The page switches between the light and the dark theme with the system setting.
5. `curl -i localhost:8080/healthz` returns `200`.
6. `GLIDEPATH_FETCH_TIME=25:00` stops the app at startup with a clear message.
7. `Ctrl+C` stops the app within 10 seconds, and the log shows a clean shutdown.
8. A handler test with `httptest.NewRecorder` checks that `/healthz` returns `503` when the store is closed.
9. The log output is JSON, and a request to `/` gives one log line.

## References

- [LLD: Pages and routes](../LLD.md#pages-and-routes)
- [LLD: CSS build](../LLD.md#css-build)
- [LLD: Configuration and secrets](../LLD.md#configuration-and-secrets)
- [LLD: Logging, health checks and shutdown](../LLD.md#logging-health-checks-and-shutdown)
- [LLD: Validation and error display](../LLD.md#validation-and-error-display)

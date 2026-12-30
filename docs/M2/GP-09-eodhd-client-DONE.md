# GP-09 EODHD client

| Field | Value |
| --- | --- |
| Milestone | M2, prices |
| Status | Done |
| Branch | `GP-09-eodhd-client` |
| Depends on | GP-08 |

## Goal

Get daily closing prices from EODHD behind the `prices.Source` interface. Check the client one time against the real API, and save that response as the test fixture.

## Scope

### Interface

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

### EODHD client

- `NewEODHD(apiKey string) *EODHD`. The base URL is a field, so tests can point it at `httptest.Server`.
- One call: `GET {base}/api/eod/{TICKER}.{EXCHANGE}?from=...&to=...&fmt=json&api_token=...`.
- The client reads `date` and `close` from each row. It decodes `close` with `json.Number`, so no `float64` is used.
- If `close` has more than 4 decimals, the client rounds it half away from zero to 4 decimals. A price with more decimals must not fail the whole fetch.
- The result is sorted by date. An empty array gives an empty list and no error.
- A status other than `200` gives an error with the status code and the first 200 bytes of the body.
- The HTTP client has a 30-second timeout.
- The client removes the `api_token` value from every error text. A failed Go HTTP call puts the full URL in its error.

### `.env` for dev work

- `.env` holds `GLIDEPATH_EODHD_API_KEY=...`. Git ignores it.
- `.env.example` is committed, with the variable names and empty values.
- The `Makefile` reads `.env` if it exists and exports its variables to `make dev` and `make test-live`.

### Check against the real API

- `TestEODHDLive` runs only when `GLIDEPATH_EODHD_API_KEY` is set and `EODHD_LIVE=1`. Otherwise it skips.
- `make test-live` sets `EODHD_LIVE=1` and runs that test only. It uses 1 of the 20 calls that the free plan allows each day.
- The test gets the last 10 days for one Xetra ETF, such as `VWCE.XETRA`, and checks the field names, the date format and the number format.
- With the flag `-update`, the test saves the raw response to `internal/prices/testdata/eodhd_eod.json`. The response holds no secret. Check that before the commit.

## Out of scope

- The fetcher. GP-10 adds it.

## Acceptance criteria

1. `make check` passes with no API key set. The live test skips.
2. Tests with `httptest.Server` and the saved fixture check:
   - The URL path and the query parameters, the API token included.
   - The prices and dates from the fixture, with no rounding error.
   - The rounding of a close with 6 decimals.
   - The error for status `401` and for status `500`.
   - An empty array.
   - A timeout through a cancelled context.
3. A test with a failed connection proves that the error text does not contain the API key.
4. `make test-live` passes with a real key, and the fixture comes from that run.
5. `git status` does not show `.env`.

## References

- [LLD: Price source and EODHD client](../LLD.md#price-source-and-eodhd-client)
- [LLD: Configuration and secrets](../LLD.md#configuration-and-secrets)
- [LLD to-do: To verify during the build](../LLD-todo.md#to-verify-during-the-build)

# GP-10 Price fetcher

| Field | Value |
| --- | --- |
| Milestone | M2, prices |
| Status | Done |
| Branch | `GP-10-fetcher` |
| Depends on | GP-08, GP-09 |

## Goal

Run the price fetch at startup and each day at the fetch time, with the date range rules, the retries and the failure handling from the LLD.

## Scope

### `prices.Fetcher`

- The fetcher defines its own small store interface with the four methods it uses: `ListETFs`, `ListPurchases`, `PriceRange` and `SavePrices`. `*store.Store` satisfies it. `prices` does not import `store`.
- Constructor arguments: the store, a `Source`, the time zone, the fetch time, a logger and a `now func() time.Time`.
- `Run(ctx)` runs until `ctx` is cancelled:
  1. One run at once.
  2. Then a `time.Timer` to the next fetch time in the configured time zone.
  3. For ETFs that failed, a retry 1 hour later, a maximum of 3 times for each daily run.
- `Status()` returns the time of the last run, and the ticker and error of each ETF that failed in it. A mutex protects the status, because the web handlers read it from another goroutine.

### Date range for each ETF

The rules from the LLD, in this order:

1. A purchase dated before the earliest stored price: `from` is the first purchase date.
2. Stored prices: `from` is the day after the latest stored price.
3. Purchases but no prices: `from` is the first purchase date.
4. No prices and no purchases: `from` is today minus 30 days.

`to` is today in the configured time zone. If `from` is after `to`, the fetcher makes no call for the ETF.

### Logging

One line for each ETF in each run, with the ticker, `from`, `to`, the number of new rows, and the error if there is one.

### `main.go`

- The fetcher starts only when `GLIDEPATH_EODHD_API_KEY` is set.
- At shutdown, `main.go` cancels the fetcher context and waits for `Run` to return before it closes the store.

## Out of scope

- The price status card on the dashboard. GP-11 adds it.

## Acceptance criteria

1. `make check` passes, with `-race`.
2. Table tests for the date range cover rules 1 to 4 and the case where `from` is after `to`.
3. A test with a fake `Source` and a real store shows that one failed ETF does not stop the others, and that the stored prices of the failed ETF stay unchanged.
4. Tests with `testing/synctest` and a fake clock check:
   - The run at startup.
   - The next run at 22:00 in `Europe/Berlin`, also across a daylight saving change.
   - 3 retries for a failed ETF, 1 hour apart, and no fourth retry.
   - `Run` returns when the context is cancelled.
5. A run in which the source returns no new prices saves 0 rows and logs no error.
6. With a real key in `.env`, `make dev` logs a startup run. With no ETFs in the database, the run makes no call.

## References

- [LLD: Price fetcher](../LLD.md#price-fetcher)
- [LLD: Logging, health checks and shutdown](../LLD.md#logging-health-checks-and-shutdown)
- [LLD: Test strategy](../LLD.md#test-strategy)

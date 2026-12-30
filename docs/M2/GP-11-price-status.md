# GP-11 Price status card

| Field | Value |
| --- | --- |
| Milestone | M2, prices |
| Status | Open |
| Branch | `GP-11-price-status` |
| Depends on | GP-10 |

## Goal

Show on the dashboard how current the stored prices are, and whether the last fetch failed.

## Scope

- A price status card on the dashboard with one row for each ETF: ticker, latest close, and the date of that close.
- An ETF with no stored price shows "No price yet".
- With no ETFs, the card shows "No ETFs yet".
- If the last run had failures, the card shows the time of the run and the error for each failed ETF.
- With no API key, the card shows "Price fetch is off: no EODHD API key".
- `web` defines its own interfaces for what it reads: `ListETFs` and `LatestPrices` from the store, and `Status()` from the fetcher. `web` does not import `store` or `prices`.
- Money shows with 2 decimals for amounts and 4 decimals for prices. Dates show as `YYYY-MM-DD`.

## Out of scope

- A "Fetch now" button.
- A warning for prices that are some days old.

## Acceptance criteria

1. `make check` passes.
2. Handler tests with a real store and a fake fetcher status cover:
   - No ETFs.
   - An ETF with a price and an ETF with no price.
   - A failed run, with the error text on the page.
   - No API key.
3. With a real key in `.env`, `make dev`, and one ETF added by hand with SQL, the dashboard shows a price after the startup run.

## References

- [LLD: Price fetcher](../LLD.md#price-fetcher)
- [LLD: Pages and routes](../LLD.md#pages-and-routes)
- [GP-10 Price fetcher](GP-10-fetcher-DONE.md)

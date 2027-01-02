# GP-24 Refetch the prices of an ETF

| Field | Value |
| --- | --- |
| Milestone | M6, value over time |
| Status | Done |
| Branch | `GP-24-refetch-prices` |
| Depends on | GP-17, GP-23 |

## Goal

Let the owner refetch all prices of one ETF from EODHD with one click, from the first purchase to the latest close.

## Background

The fetcher already backfills when a purchase is older than the earliest stored price. A manual refetch helps in three cases:

1. **At once.** After the owner enters the opening purchases in GP-16, the backfill otherwise waits for the next fetcher run at 22:00, or for a pod restart.
2. **A gap or a wrong price inside the stored range.** The fetcher only adds dates after the latest stored price, so it never repairs older data.
3. **A correction at EODHD.** The stored price stays as it was.

## Scope

### Button

- Each row of the ETFs table gets a "Refetch prices" button.
- The button asks first: "Refetch all prices of VWCE from EODHD? This uses 1 API call." The question shows in a modal dialog, not in the `confirm()` box of the browser. The same dialog now asks for the delete of a category and a purchase.
- With price fetch off, because there is no key, the button does not show.

### Route and handler

```
POST /etfs/{id}/refetch
```

1. `from` is the date of the first purchase of the ETF. With no purchases, it is today minus 30 days, as fetcher rule 4.
2. `to` is the expected close date of GP-23.
3. The handler calls `ClosingPrices` for that range, with the 10-second limit of the ticker check.
4. It replaces all stored prices of the ETF with the result, with `ReplacePrices` from GP-17, in one transaction.

| Result | Action |
| --- | --- |
| Prices come back | Replace the stored prices. Show "Saved 182 prices for VWCE." |
| No rows | Keep the stored prices. Show "EODHD returned no prices for VWCE.XETRA. The stored prices are unchanged." |
| An error, such as a timeout or `ErrUnknownSymbol` | Keep the stored prices. Show "The prices of VWCE could not be refetched. Try again later." Log the error. |

- The message shows in the notice area above the ETFs table, from GP-17. The response is the table container, as for the other ETF changes.
- `web` gets the refetch as a function in `web.Options`, as it gets the ticker check. `main.go` builds it on the same EODHD client and the same expected close rule. A nil function means price fetch is off.

## Out of scope

- A refetch of all ETFs with one click.
- A refetch from a date that the owner chooses.

## Acceptance criteria

1. `make check` passes.
2. Handler tests with a fake refetch function cover:
   - A successful refetch that replaces a price with a gap and a wrong value.
   - No rows, and an error: the stored prices stay unchanged in both.
   - The range: from the first purchase, and today minus 30 days with no purchases.
   - No button with price fetch off.
3. With the real key and `make dev`, a refetch of one ETF saves its prices from its first purchase, and the price status card shows the latest close.

## References

- [GP-17 Check the ticker with EODHD](../M3/GP-17-ticker-check-DONE.md)
- [GP-23 Fetch only when a new close can exist](../M5/GP-23-fetch-expected-close-DONE.md)
- [GP-16 Live data entry and restore test](../M3/GP-16-live-data-entry-DONE.md)

# GP-08 Domain types and price store methods

| Field | Value |
| --- | --- |
| Milestone | M2, prices |
| Status | Done |
| Branch | `GP-08-domain-types-and-price-store` |
| Depends on | GP-2 |

## Goal

Add the `domain` types and the store methods that the fetcher (GP-10) and the price status card (GP-11) need.

## Scope

### `internal/domain` types

The types from the LLD, with two more fields on `ETF`:

```go
type Category struct {
    ID       int64
    Name     string
    TargetBP int64
}

type ETF struct {
    ID         int64
    Ticker     string
    Name       string // new: the pages show it
    Exchange   string // new: the fetcher needs it for the EODHD symbol
    CategoryID int64
    IsDefault  bool
}

type Purchase struct {
    ID    int64
    ETFID int64
    Date  value.Date
    Units int64
    Price value.Money
    Fee   value.Money
}

type Price struct {
    Date  value.Date
    Close value.Money
}
```

`domain` imports `value` only. This ticket adds no functions to `domain`.

### Store methods

| Method | Notes |
| --- | --- |
| `ListETFs(ctx) ([]domain.ETF, error)` | Sorted by ticker. |
| `ListPurchases(ctx) ([]domain.Purchase, error)` | Sorted by date, then ID. |
| `PriceRange(ctx, etfID) (first, last value.Date, ok bool, err error)` | `ok` is false when the ETF has no prices. |
| `SavePrices(ctx, etfID, []domain.Price) (int, error)` | One transaction, `INSERT ... ON CONFLICT DO NOTHING`. Returns the number of new rows, for the fetcher log. |
| `LatestPrices(ctx) (map[int64]domain.Price, error)` | The latest close for each ETF that has prices. |

`SavePrices` returns `(int, error)`, not `error` as in the LLD. The LLD store section changes to match.

## Out of scope

- The create, update and delete methods for categories, ETFs and purchases. M3 adds them.
- `PriceHistory`. M6 adds it.

## Acceptance criteria

1. `make check` passes.
2. Tests use a real store in `t.TempDir()`. A test helper adds categories, ETFs and purchases with plain SQL.
3. `ListPurchases` returns purchases in date order, also when they are inserted in another order.
4. `PriceRange` returns `ok = false` for an ETF with no prices, and the correct first and last dates otherwise.
5. `SavePrices` with 3 prices, 1 of them already stored, returns 2 and leaves the stored price unchanged.
6. `SavePrices` with an empty list returns 0 and no error.
7. `LatestPrices` returns one price for each ETF that has prices, and no entry for an ETF without prices.

## References

- [LLD: Store](../LLD.md#store)
- [LLD: Domain: spread](../LLD.md#domain-spread)
- [LLD: Domain: performance](../LLD.md#domain-performance)

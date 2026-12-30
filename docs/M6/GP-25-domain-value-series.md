# GP-25 Domain value series

| Field | Value |
| --- | --- |
| Milestone | M6, value over time |
| Status | Open |
| Branch | `GP-25-domain-value-series` |
| Depends on | GP-21 |

## Goal

Calculate the portfolio value and the cumulative paid in for each day, from the first purchase to today, for the value chart (US6).

## Scope

### Function in `internal/domain`

The function of LLD item 7b:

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

### Rules

The rules of LLD item 7b:

- **Every day.** One point for each calendar day from the first purchase to `today`, weekends and holidays included.
- **Value.** Σ over the ETFs of units held on that day × the most recent close on or before that day.
- **Paid in.** Σ (units × price + fee) of the purchases on or before that day.
- **Fallback.** On a day when an ETF has units but no close on or before that day, the value uses the price per unit of the most recent purchase of that ETF.
- **No error.** An ETF always has a purchase before it has units, and a purchase always has a price.
- **Method.** One walk forward through the days, with one position in each sorted price list. No search of the full list for each day.
- **No purchases.** The result is empty.

## Out of scope

- The chart and the dashboard tabs. GP-26 adds them.
- The store method that loads all prices. GP-26 adds it.

## Acceptance criteria

1. `make check` passes.
2. **PRD September example**, as in GP-21: on the last day, value €199.50 and paid in €200.00.
3. A weekend: Saturday and Sunday use the close of Friday.
4. The fallback: a purchase dated before the first stored close uses the purchase price until the first close.
5. Two ETFs, one bought later: before its first purchase, it adds nothing to value or paid in.
6. Paid in steps up on each purchase date, fee included, and stays flat between purchases.
7. No purchases gives an empty result. `today` before the first purchase gives an empty result.
8. A test with 3 years of daily prices for 5 ETFs runs in well under one second.

## References

- [PRD: US6 View value over time](../PRD.md#user-stories)
- [LLD: Domain: value over time](../LLD.md#domain-value-over-time)
- [GP-21 Domain performance](../M5/GP-21-domain-performance-DONE.md)

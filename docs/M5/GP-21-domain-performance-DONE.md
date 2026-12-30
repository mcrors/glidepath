# GP-21 Domain performance

| Field | Value |
| --- | --- |
| Milestone | M5, performance |
| Status | Done |
| Branch | `GP-21-domain-performance` |
| Depends on | GP-18 |

## Goal

Calculate what the owner paid in, what it is worth now, and the gain, for the whole portfolio, for each category and for each ETF. Also calculate the current share of each category against its target. The function is pure Go, as the spread is.

## Scope

### Function in `internal/domain`

The types and the signature of LLD item 7a:

```go
func CalcPerformance(
    categories []Category,
    etfs       []ETF,
    purchases  []Purchase,
    latest     map[int64]Price,
) (Performance, error)
```

`Performance` has `Total`, `Categories` and `ETFs`, each with `Figures`: `PaidIn`, `Value`, `Gain` and `GainBP`. Each category also has `AllocationBP` and `TargetBP`. Each ETF also has `Units` and its latest `Price`.

### Rules

| Figure | Rule |
| --- | --- |
| Paid in | Σ (units × price per unit + fee) over the purchases. |
| Value | Units held × latest close. It uses the `categoryValues` helper of GP-18 for the categories. |
| Gain | Value − paid in. |
| Gain % | Gain ÷ paid in, in basis points. |
| Allocation % | Value of the category ÷ total value, in basis points. |

- **Rounding.** Gain % and allocation % round half away from zero to a whole basis point.
- **Paid in of zero.** Gain % has no meaning. A field `HasGainBP` is false, and the page shows "–".
- **Total value of zero.** Allocation % has no meaning. `HasAllocation` is false for each category.
- **Order.** Categories in the order of `categories`, ETFs in the order of `etfs`. ETFs with no purchases are left out.
- **Error.** An ETF with units held and no stored price gives a `*PerformanceError` with the IDs of those ETFs, so the page can name them.
- **Change to the LLD.** `HasGainBP` and `HasAllocation` are new fields. The LLD section changes to match.

## Out of scope

- The dashboard. GP-22 adds it.
- Value over time. M6 adds it.

## Acceptance criteria

1. `make check` passes.
2. **PRD September example**, with whole units:

   | Date | Purchase | Paid in so far |
   | --- | --- | --- |
   | March | 20 units at €5.00 | €100 |
   | July | 18 units at €5.50, fee €1 | €200 |

   With a latest close of €5.25 for the 38 units: paid in €200.00, value €199.50, gain −€0.50, gain % −25 bp.
3. A portfolio with three categories and two ETFs in one category checks the figures for each category and each ETF, and that the allocations total 10000 bp within rounding.
4. Tests for rounding half away from zero, for a positive and a negative gain.
5. Tests for a paid in of zero and a total value of zero.
6. A test for an ETF with units and no price, which returns the error with its ID.

## References

- [PRD: Performance](../PRD.md#performance)
- [LLD: Domain: performance](../LLD.md#domain-performance)
- [GP-18 Domain spread](../M4/GP-18-domain-spread-DONE.md)

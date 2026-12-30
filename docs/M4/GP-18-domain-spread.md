# GP-18 Domain spread

| Field | Value |
| --- | --- |
| Milestone | M4, spread |
| Status | Open |
| Branch | `GP-18-domain-spread` |
| Depends on | GP-15 |

## Goal

Calculate the spread: how many whole units of each default ETF to buy with an amount, so new money moves the portfolio toward its targets. The function is pure Go, with no database, HTTP or clock code, so the PRD example runs as a plain unit test.

## Scope

### Functions in `internal/domain`

```go
// UnitsHeld totals the units of each ETF over all purchases.
func UnitsHeld(purchases []Purchase) map[int64]int64

// Spread is the function of LLD item 6a.
func Spread(
    amount     value.Money,
    categories []Category,
    etfs       []ETF,
    units      map[int64]int64, // ETF ID → units held
    latest     map[int64]Price, // ETF ID → latest stored price
) (SpreadResult, error)
```

`SpreadResult` and `SpreadLine` are as in the LLD. A helper that calculates the current value of each category is unexported, so performance (M5) can use it too.

### Steps

The steps of the PRD, with the rules of the LLD:

1. Current value of each category: the units of all its ETFs × their latest close.
2. New total = current total + amount.
3. Target value of each category = new total × target. Gap = target value − current value.
4. The amount is split over the categories with a gap greater than zero, in proportion to their gaps. `value.MulDiv` calculates each share and rounds down.
5. Each share buys the whole units of the default ETF of its category that it covers.
6. Leftover pass, rule B of LLD item 6c:
   1. Sort the categories with a gap greater than zero by gap, largest first. On a tie, the lower category ID goes first.
   2. Buy one unit in the first category whose unit price the leftover covers.
   3. Calculate the gaps again, with the units bought so far, and repeat.
   4. Stop when no category with a gap greater than zero has a unit that the leftover covers.
7. The result has one line for each category with a default ETF, in the order of `categories`, with units, cost, and the price with its date. Units can be 0.

### Errors and warning

`Spread` collects all problems of LLD item 6e and returns them together in one error of type `*SpreadError`. Each problem has a kind and the ID of the category or ETF, so the page can link to the fix.

| Problem | Kind |
| --- | --- |
| The amount is zero or less | `ProblemAmount` |
| The targets do not total 100% | `ProblemTargets` |
| A category with a target above 0% has no default ETF | `ProblemNoDefault` |
| A default ETF has no stored price | `ProblemNoPrice` |
| An ETF with units held has no stored price | `ProblemNoPrice` |

- A category with a 0% target and no ETFs is skipped.
- If the amount buys no units, the result has 0 units on each line, the full amount as leftover, and the warning "The amount buys no units."

## Out of scope

- The page. GP-19 adds it.
- Fees. LLD item 6d leaves them out.

## Acceptance criteria

1. `make check` passes.
2. **PRD example.** Targets 60/15/25, current values €7,000, €1,500 and €1,500, amount €1,000. With unit prices of €100, €30 and €50, the result is:

   | Category | Share | Units after step 5 | After the leftover pass |
   | --- | --- | --- | --- |
   | Whole market | €0 | 0 | 0 |
   | Small cap | €107.1428 | 3 (€90) | 3 (€90) |
   | Bonds | €892.8571 | 17 (€850) | 18 (€900) |

   Leftover €10. The leftover pass buys one bond unit, because bonds have the larger gap (€400 against €60), and a bond unit (€50) fits in €60. After that, €10 covers no unit.
3. **LLD rule B example.** €60 left, bonds have the largest gap with a unit at €110, small cap is below target with a unit at €40: the pass buys 1 small-cap unit and leaves €20.
4. Tests for the tie rule, and for a category above target that gets no leftover unit even when its unit fits.
5. One test for each problem kind, and one test with three problems at the same time that returns all three.
6. A test for the "buys no units" warning.
7. `UnitsHeld` totals purchases of the same ETF, and has no entry for an ETF with no purchases.
8. A fuzz test with random amounts, holdings and prices checks the invariants of the LLD test strategy:
   1. The total cost is never more than the amount.
   2. No category with a gap of zero or less at the start gets units.
   3. At the end, the leftover is less than the unit price of each category that is still below target.

## References

- [PRD: Spread](../PRD.md#spread)
- [LLD: Domain: spread](../LLD.md#domain-spread)
- [LLD: Test strategy](../LLD.md#test-strategy)

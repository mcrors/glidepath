# GP-19 Spread page (US4)

| Field | Value |
| --- | --- |
| Milestone | M4, spread |
| Status | Done |
| Branch | `GP-19-spread-page` |
| Depends on | GP-18 |

## Goal

Let the owner enter an amount and see at once how many units of each default ETF to buy. The page logs nothing. The result is a suggestion only.

## Scope

### Routes

```
GET /spread                  spread page
GET /spread/result?amount=   spread result (partial)
```

- `/spread?amount=1000` also works as a full page with the result, so a link or a reload keeps the amount.
- The amount field uses the htmx settings of LLD item 11b: `hx-get="/spread/result"`, `hx-trigger="input changed delay:300ms"`, `hx-target="#spread-result"`.
- Under the field, the page shows the note of LLD item 6d: "Fees are not included. Leave room for DEGIRO order fees."

### Handler

1. Read the amount with the form helpers of GP-12, from the query string. Comma and point both work.
2. Load the categories, the ETFs, the purchases and the latest prices from the store.
3. Call `domain.UnitsHeld` and `domain.Spread`.

### Result block

| Case | Content |
| --- | --- |
| Empty amount | "Enter an amount to see the spread." |
| Amount that is not valid | The message of the money helper, such as "Enter an amount such as 98.45." |
| Valid result | A table with one row for each category: category, ETF ticker, price with its date, units and cost. Under it: the total to invest and the leftover. |
| Warning | The warning above the table, such as "The amount buys no units." |
| Spread errors | A list of the problems, each with a link to the page that fixes it. |

The result block always answers with status `200`, also for an amount that is not valid. It is a calculation, not a saved form.

| Problem | Text | Link |
| --- | --- | --- |
| `ProblemAmount` | "Enter an amount greater than 0." | None |
| `ProblemTargets` | "The targets total 95.00%. They must total 100%." | Categories page |
| `ProblemNoDefault` | "Bonds has no default ETF." | ETFs page |
| `ProblemNoPrice` | "VWCE has no stored price yet." | Dashboard, with the price status card |

Amounts and prices use the formats of GP-15, with thousands separators.

### Nav

The Spread link in the nav works.

## Out of scope

- A button to log the suggested purchases.
- Fees.

## Acceptance criteria

1. `make check` passes.
2. Handler tests with a real store cover:
   - The PRD example from GP-18, with the units, costs and leftover on the page.
   - An empty amount, an amount that is not valid, and `0`.
   - Each problem text with its link.
   - The warning.
   - `/spread?amount=1000` as a full page with the result.
   - An htmx request to `/spread/result` that returns only the result block.
3. In a browser with `make dev` and your test data, the result updates while you type.
4. The Spread link in the nav works.

## References

- [PRD: US4 Ask for a spread](../PRD.md#user-stories)
- [LLD: Domain: spread](../LLD.md#domain-spread)
- [LLD: htmx partial updates](../LLD.md#htmx-partial-updates)
- [GP-18 Domain spread](GP-18-domain-spread-DONE.md)

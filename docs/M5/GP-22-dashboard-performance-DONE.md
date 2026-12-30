# GP-22 Performance on the dashboard (US5)

| Field | Value |
| --- | --- |
| Milestone | M5, performance |
| Status | Done |
| Branch | `GP-22-dashboard-performance` |
| Depends on | GP-21 |

## Goal

Show on the dashboard whether the owner is up or down: paid in, current value and gain, for the total, for each category and for each ETF, and the current split against the targets.

## Scope

### Total

The "N purchases logged" card becomes a row of four stat blocks:

| Stat | Example |
| --- | --- |
| Paid in | €200.00 |
| Current value | €199.50 |
| Gain | −€0.50 |
| Gain % | −0.25% |

- A gain above zero shows in green with a `+` sign. A gain below zero shows in red with a `−` sign.
- A gain % with no paid in shows "–".
- With no purchases, the card keeps its current "No purchases yet" text.

### Categories

A table with one row for each category: name, paid in, value, gain, gain %, current allocation %, target %, and the difference in percentage points. The current split shows in this table as numbers.

### ETFs

A table with one row for each ETF with purchases: ticker, name, units, paid in, value, gain and gain %. It has no latest close, because the price status card under it already shows the latest close and its date.

### Problems

If an ETF with units has no stored price, the page cannot calculate a value. The performance cards then show "VWCE has no stored price yet." with a link to the price status card, in place of the figures. The price status card still shows.

### Formats

Amounts as in GP-15, such as €1,700.00. Percentages with 2 decimals and a sign for gains, such as +1.23% and −0.25%.

## Out of scope

- A pie chart of the split. It is in the "Later versions" list of the LLD to-do.
- Value over time. M6 adds it.

## Acceptance criteria

1. `make check` passes.
2. Handler tests with a real store cover:
   - The PRD September example from GP-21 on the dashboard.
   - A positive and a negative gain, each with its color class and sign.
   - The category table with allocation, target and difference.
   - The ETF table.
   - "–" for a gain % with no paid in.
   - An ETF with no price, with the message and the link.
   - No purchases.
3. In a browser with `make dev` and your test data, the figures are correct when you check one ETF by hand.

## References

- [PRD: US5 View performance](../PRD.md#user-stories)
- [LLD: Domain: performance](../LLD.md#domain-performance)
- [GP-21 Domain performance](GP-21-domain-performance-DONE.md)

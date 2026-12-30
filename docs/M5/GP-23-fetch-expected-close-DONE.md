# GP-23 Fetch only when a new close can exist

| Field | Value |
| --- | --- |
| Milestone | M5, performance (a fix to the M2 fetcher) |
| Status | Done |
| Branch | `GP-23-fetch-expected-close` |
| Depends on | GP-10 |

## Goal

Stop fetcher calls that cannot return a new price. The EODHD free plan allows 20 calls a day, and the live app, dev work and the ticker check share them.

## Background

On 2026-12-30, each restart of `make dev` made 5 calls, one for each ETF, and saved nothing:

- All 5 ETFs had their latest price on 2026-12-29.
- `from` was the day after, 2026-12-30, and `to` was today, 2026-12-30, so the fetcher made a call.
- Xetra publishes the close of a day only in the evening, so each call returned no rows.

The same happens on a Saturday or a Sunday, and at each pod start in the live app.

A second case: rule 1, the backfill, runs when the first purchase is before the earliest stored price. A purchase with a Saturday or Sunday date has no price on that day, so the earliest price is always after it, and rule 1 refetches the full range on every run.

## Scope

### Expected close date

A new function calculates the latest date whose close can exist:

1. Before the fetch time (22:00 `Europe/Berlin`), it is yesterday. From the fetch time on, it is today.
2. If that date is a Saturday or a Sunday, it moves back to the Friday before.

`to` is the expected close date, not today. If `from` is after `to`, the fetcher makes no call. The run logs "fetch skipped, prices up to date" as before.

### Backfill rule

Rule 1 compares the earliest stored price with the first weekday on or after the first purchase, not with the first purchase itself.

### Other

- `value.Date` gets a `Weekday()` method.
- The LLD fetcher section changes to match.

## Out of scope

- Xetra holidays, such as 1 January. On a holiday, the fetcher still makes one call that returns no rows. A holiday list needs yearly maintenance.

## Acceptance criteria

1. `make check` passes.
2. Table tests for the expected close date: before and after 22:00 on a weekday, Saturday, Sunday, Monday before 22:00 (gives the Friday before), and a daylight saving change.
3. A test with a real store: ETFs with a price on the expected close date make no call.
4. A test for rule 1 with a first purchase on a Sunday and the earliest price on the Monday after: no backfill.
5. With `make dev` on a weekday before 22:00, a restart makes no call when all ETFs have yesterday's price.

## References

- [GP-10 Price fetcher](../M2/GP-10-fetcher-DONE.md)
- [LLD: Price fetcher](../LLD.md#price-fetcher)
- [LLD to-do: Constraints to keep in view](../LLD-todo.md#constraints-to-keep-in-view)

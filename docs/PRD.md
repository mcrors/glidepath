# Glidepath PRD

14 Oct 2026 · @Rory

## Overview

Glidepath tracks a passive ETF portfolio held in three categories and tells the owner how to split each new contribution so the portfolio moves toward its target allocation.

The owner buys through DEGIRO, a few times a year, and never sells before retirement. Today the split is worked out by hand. Glidepath replaces that with a single question: "I have this much to invest; how many units of each ETF should I buy?" It also records every purchase so the owner can see what was paid in, what it is worth now, and how that has changed over time.

## Goals and non-goals

The app does one job well: keep the allocation on target using new money only.

**Goals**

- Suggest how many whole units of each ETF to buy for a given amount, using current holdings, targets and latest prices.
- Keep a log of every purchase.
- Show total paid in against current value, as an amount and a percentage.
- Show portfolio value over time.
- Let the owner change category targets as the plan shifts toward bonds.

**Non-goals**

- Selling. The owner does not sell before retirement.
- Fractional units. DEGIRO sells whole units only.
- Placing trades or connecting to DEGIRO.
- Tax reporting.
- Multiple users or shared portfolios.
- Advice on which ETFs to hold. The owner picks them.

## Concepts

Four things make up the domain. Targets live on categories, and an ETF belongs to exactly one category.

| Concept | What it holds | Notes |
| --- | --- | --- |
| Category | Name, target % | Expected set: whole market, small cap, bonds. Targets across all categories must total 100%. |
| ETF | Ticker, name, exchange listing, category, default flag | A category can hold several ETFs. Exactly one per category is the default and receives new money. |
| Purchase | Date, ETF, units, price per unit, fee | Copied from the DEGIRO confirmation. Existing holdings enter as an opening purchase. |
| Price | ETF, date, closing price (EUR) | Fetched from an external source and stored locally. |

Units held on a date = sum of units from purchases on or before that date. Paid in = sum of (units × price + fee) over all purchases.

## User stories

Six stories cover the product, listed in suggested build order.

**US1. Manage categories.** As the owner, I want to create and edit categories with a target percentage, so the app knows my intended split.

- Create a category with a name and target %.
- Edit a category's name and target %.
- The app warns when targets do not total 100%, and the spread is unavailable until they do.
- A category that still holds ETFs cannot be deleted.

**US2. Manage ETFs.** As the owner, I want to add and edit ETFs and assign each to a category, so holdings roll up to the right bucket.

- Add an ETF with ticker, name, exchange listing and category.
- Edit any of those fields, including moving it to another category.
- Mark one ETF per category as the default. Setting a new default clears the old one.

**US3. Log a purchase.** As the owner, I want to record each buy from DEGIRO, so the app knows what I hold and what I paid.

- Enter date, ETF, units, price per unit and fee.
- Units are whole numbers greater than zero.
- Edit or delete a purchase to fix a typo.
- Existing holdings are entered the same way, as an opening purchase.

**US4. Ask for a spread.** As the owner, I want to enter an amount and get the units to buy per ETF, so new money moves the portfolio toward target.

- Input: an amount in EUR. Output: units and cost per default ETF, plus leftover cash.
- Uses current holdings, current targets and the latest stored price per ETF.
- Shows the price date used for each ETF.
- Nothing is logged. The result is a suggestion only.
- If the amount buys no units, the answer is zero units with the full amount left over, plus a warning.

**US5. View performance.** As the owner, I want to see paid in against current value, so I know whether I am up or down.

- Shows total paid in, current value, gain or loss in EUR, and gain or loss as % of paid in.
- Shows the same figures per category and per ETF.
- Shows current allocation % against target % per category.

**US6. View value over time.** As the owner, I want a chart of portfolio value over time, so I can see how holdings have changed.

- Plots daily value from the first purchase to today.
- Plots cumulative paid in on the same chart.
- Days without a price use the most recent earlier close.

**Enabler. Fetch prices.** US4 to US6 depend on this. It has no user-facing story of its own.

- Fetch daily closing prices per ETF for its chosen exchange listing.
- Store prices locally. Fetch only dates not already stored.
- A failed fetch leaves stored prices untouched and shows the date of the latest price.

## Calculations

Two calculations carry the product. Each worked example below is also an acceptance test.

### Spread

The spread splits new money across categories using buys only.

1. New total = current value + amount.
2. For each category, target value = new total × target %.
3. Gap = target value minus current value.
4. Categories with a gap of zero or less get nothing.
5. The amount is split across the remaining categories in proportion to their gaps.
6. Each category's share buys floor(share ÷ price) units of its default ETF.
7. Leftover pass: while the leftover covers one unit of the default ETF in the category furthest below target, buy one more unit there.
8. Report units, cost per ETF, and final leftover.

Example: targets 60/15/25, €1,000 to invest, current total €10,000, new total €11,000.

| Category | Target at €11,000 | Current | Gap | Share before rounding |
| --- | --- | --- | --- | --- |
| Whole market | €6,600 | €7,000 | −€400 | €0 |
| Small cap | €1,650 | €1,500 | €150 | €107.14 |
| Bonds | €2,750 | €1,500 | €1,250 | €892.86 |

Shares are €1,000 × 150 ÷ 1,400 and €1,000 × 1,250 ÷ 1,400.

### Performance

Performance compares money paid in with what it is worth today.

- Value on date D = sum over ETFs of (units held on D × closing price on D).
- Gain = current value minus paid in.
- Gain % = gain ÷ paid in.

Example: €100 invested in March. The fund rises 10% by July. Another €100 invested in July. The fund falls 5% by September.

| Date | Paid in | Value |
| --- | --- | --- |
| March | €100 | €100.00 |
| July, before buying | €100 | €110.00 |
| July, after buying | €200 | €210.00 |
| September | €200 | €199.50 |

Result in September: gain −€0.50, gain % −0.25%. The fund itself is up about 4.5% over the same period. The two figures differ because the July money caught the whole fall. Glidepath reports the owner's figure.

## Open questions

- [ ] Actual target split. 60/15/25 is a worked example only.
- [x] Price source. Resolved in the HDD: the EODHD free plan, end-of-day prices.
- [ ] Exchange listing per ETF, to match where DEGIRO executes the buys (likely Xetra, EUR).
- [x] Platform and stack. Resolved in the HDD: one Go binary with SQLite on the homelab k3s cluster.

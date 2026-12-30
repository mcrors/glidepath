# GP-17 Check the ticker with EODHD when an ETF is added

| Field | Value |
| --- | --- |
| Milestone | M3, data entry |
| Status | Done |
| Branch | `GP-17-ticker-check` |
| Depends on | GP-15 |

## Goal

Stop a typo in a ticker or an exchange before it gets into the database. A wrong symbol makes the fetcher fail for that ETF every night. The check also gives a new ETF its first prices at once.

## Background

- The owner adds about 5 ETFs, a few times in the life of the app.
- A daily download of the EODHD symbol list was considered and rejected. The list changes very slowly, a daily download uses calls from the 20 a day that the live app and dev work share, and it needs a new table, a fetch job and a search UI.
- This check reuses the GP-09 client and costs 1 call for each check.

## Scope

### Check

When the owner adds an ETF, or changes the ticker or the exchange of an ETF, the handler calls `ClosingPrices` for that symbol for the last 14 days before it saves:

| Result | Action |
| --- | --- |
| Prices come back | Save the ETF, then save these prices. |
| No rows, or EODHD answers that the symbol does not exist | Show "EODHD has no prices for VWCE.XETRA. Check the ticker and the exchange." under the ticker. Save nothing. |
| Another error, such as a timeout or a status 5xx | Show "The ticker could not be checked with EODHD. Try again later." Save nothing. Log the error. |
| Price fetch is off, because there is no key | Save with no check. The page shows "The ticker was not checked, because price fetch is off." |

- An edit that changes only the name or the category makes no call.
- The check has a 10-second limit, so the form does not wait for the full 30-second client timeout.
- The ETF and its prices are saved in two steps. If the save of the prices fails, the ETF stays, and the next fetcher run gets its prices.

### Wiring

- `web` does not import `prices`. `main.go` passes the check as a function in `web.Options`, built on the same EODHD client as the fetcher. A nil function means that price fetch is off.
- The web `Store` interface gets `SavePrices`.

### Verify first

Before the code is final, use 1 live call to see the EODHD answer for a symbol that does not exist, such as `XXXX.XETRA`. The status code and the body decide how the client tells "does not exist" from other errors. Record the result in this ticket.

Result on 2026-12-30: EODHD answers `404` with the plain-text body `Ticker Not Found.` for `XXXX.XETRA`. The client maps a `404` to `domain.ErrUnknownSymbol`. The body is the fixture `internal/prices/testdata/eodhd_not_found.txt`.

### Change of symbol

If the ticker or the exchange of an ETF with stored prices changes, those prices belong to the old symbol. The save replaces all stored prices of the ETF with the checked prices, in one transaction (`ReplacePrices`). With price fetch off, the save removes the old prices, and the fetcher fills them at its next run.

## Out of scope

- Autofill of the ETF name.
- A daily download of the EODHD symbol list.

## Acceptance criteria

1. `make check` passes.
2. Handler tests with a fake check function cover each row of the result table, for add and for edit.
3. A test proves that an edit of only the name or the category makes no call.
4. A test proves that a successful add saves the prices, and the price status card shows them.
5. With the real key and `make dev`, an add of `VWCE` on `XETRA` saves the ETF with prices, and an add of `XXXX` on `XETRA` shows the message and saves nothing.

## References

- [GP-09 EODHD client](../M2/GP-09-eodhd-client-DONE.md)
- [GP-14 ETFs page](GP-14-etfs-DONE.md)
- [LLD to-do: Constraints to keep in view](../LLD-todo.md#constraints-to-keep-in-view)

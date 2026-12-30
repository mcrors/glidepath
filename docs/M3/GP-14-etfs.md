# GP-14 ETFs page (US2)

| Field | Value |
| --- | --- |
| Milestone | M3, data entry |
| Status | Open |
| Branch | `GP-14-etfs` |
| Depends on | GP-13 |

## Goal

Let the owner add and edit ETFs, put each one in a category, and choose the default ETF of each category.

## Scope

### Store

| Method | Notes |
| --- | --- |
| `GetETF(ctx, id)` | `ErrNotFound`. |
| `CreateETF(ctx, domain.ETF)` | Returns the new ID. `ErrDuplicate` for a ticker and exchange that exist. |
| `UpdateETF(ctx, domain.ETF)` | `ErrNotFound`, `ErrDuplicate`. |
| `SetDefaultETF(ctx, id)` | One transaction: clear the old default of the category, set the new one. `ErrNotFound`. |

These are the default rules:

- **First ETF.** If the category of a new ETF has no default, the new ETF becomes the default.
- **Move.** If the owner moves the default ETF to another category, it stops being the default. The old category then has no default, and the spread lists that as an error in M4.
- `UpdateETF` does not change `IsDefault`. Only `CreateETF` and `SetDefaultETF` do.

### Page and routes

The routes from the LLD:

```
GET    /etfs                      list and add form
POST   /etfs                      add
GET    /etfs/{id}/edit            row as form (partial)
GET    /etfs/{id}                 row as text (partial, cancel)
PUT    /etfs/{id}                 save
POST   /etfs/{id}/default         set as default
```

- The table shows the ticker, the name, the exchange, the category and a "Default" badge, with Edit and "Set default" buttons.
- "Set default" returns the full table body, because the old default changes too.
- The add form has ticker, name, exchange and a category select list. The exchange field starts with `XETRA`.
- The app changes the ticker and the exchange to upper case.
- If no category exists, the page shows "Add a category first" with a link to the categories page, and no add form.
- There is no delete. The PRD has no story for it.

### Messages

| Case | Message |
| --- | --- |
| Ticker and exchange that exist | "An ETF with this ticker and exchange already exists." |
| Category that does not exist | "Select a category." |

## Out of scope

- The price fetch for a new ETF. The fetcher gets its prices at the next run, and the price status card shows "No price yet" until then.

## Acceptance criteria

1. `make check` passes.
2. Store tests cover:
   - Each method and each named error.
   - The first ETF in a category becomes the default, and the second does not.
   - `SetDefaultETF` leaves exactly one default in the category.
   - A move of the default ETF clears its default flag.
3. Handler tests cover add, a duplicate, edit, cancel, save, set default, and the page with no categories.
4. In a browser with `make dev`, you can add two ETFs to one category and move the default from one to the other.
5. The ETFs link in the nav works.

## References

- [PRD: US2 Manage ETFs](../PRD.md#user-stories)
- [LLD: Pages and routes](../LLD.md#pages-and-routes)
- [LLD: Store](../LLD.md#store)
- [GP-13 Categories page](GP-13-categories-DONE.md)

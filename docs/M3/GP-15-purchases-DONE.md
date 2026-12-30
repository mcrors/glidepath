# GP-15 Purchases page (US3)

| Field | Value |
| --- | --- |
| Milestone | M3, data entry |
| Status | Done |
| Branch | `GP-15-purchases` |
| Depends on | GP-14 |

## Goal

Let the owner log each buy from DEGIRO, and fix or delete a purchase with a typo. Existing holdings go in as opening purchases.

## Scope

### Store

| Method | Notes |
| --- | --- |
| `GetPurchase(ctx, id)` | `ErrNotFound`. |
| `CreatePurchase(ctx, domain.Purchase)` | Returns the new ID. |
| `UpdatePurchase(ctx, domain.Purchase)` | `ErrNotFound`. |
| `DeletePurchase(ctx, id)` | `ErrNotFound`. |

### Page and routes

The routes from the LLD:

```
GET    /purchases                 log and add form
POST   /purchases                 add
GET    /purchases/{id}/edit       row as form (partial)
GET    /purchases/{id}            row as text (partial, cancel)
PUT    /purchases/{id}            save
DELETE /purchases/{id}            delete
```

- The table shows the date, the ETF ticker, the units, the price per unit, the fee and the total cost, newest first. Total cost is units × price + fee.
- The add form has date, an ETF select list, units, price per unit and fee. The date field starts with today. The fee field starts with 0.
- Delete asks "Delete this purchase?" first.
- If no ETF exists, the page shows "Add an ETF first" with a link to the ETFs page, and no add form.

### Field rules

The rules from the LLD:

| Field | Rule | Message |
| --- | --- | --- |
| Date | `YYYY-MM-DD`, not after today in `Europe/Berlin` | "The date cannot be in the future." |
| ETF | Must exist | "Select an ETF." |
| Units | Whole number greater than 0 | "Enter a whole number of units greater than 0." |
| Price per unit | Greater than 0, maximum 4 decimals | "Enter a price greater than 0." |
| Fee | 0 or more, maximum 4 decimals | "Enter a fee of 0 or more." |

## Out of scope

- Units held and paid in. M5 calculates them.
- An immediate price fetch after a new purchase. The next fetcher run does the backfill.

## Acceptance criteria

1. `make check` passes.
2. Store tests cover each method and each named error.
3. Handler tests cover:
   - Add, with the new row in the table body.
   - Each field rule, with `422` and its message, and the values typed by the owner still in the form.
   - Edit, cancel, save and delete.
   - The total cost of a row, for example 10 × €98.4567 + €1.50 = €986.07.
   - The page with no ETFs.
4. In a browser with `make dev`, you can add, edit and delete a purchase.
5. The Purchases link in the nav works.

## References

- [PRD: US3 Log a purchase](../PRD.md#user-stories)
- [LLD: Validation and error display](../LLD.md#validation-and-error-display)
- [LLD: Pages and routes](../LLD.md#pages-and-routes)
- [GP-14 ETFs page](GP-14-etfs-DONE.md)

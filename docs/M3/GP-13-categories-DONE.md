# GP-13 Categories page (US1)

| Field | Value |
| --- | --- |
| Milestone | M3, data entry |
| Status | Done |
| Branch | `GP-13-categories` |
| Depends on | GP-12 |

## Goal

Let the owner create, edit and delete categories with a target %, and see when the targets do not total 100%.

## Scope

### Store

| Method | Notes |
| --- | --- |
| `ListCategories(ctx)` | Sorted by name. |
| `GetCategory(ctx, id)` | `ErrNotFound` if no row has the ID. |
| `CreateCategory(ctx, name, targetBP)` | Returns the new ID. `ErrDuplicate` for a name that exists. |
| `UpdateCategory(ctx, domain.Category)` | `ErrNotFound`, `ErrDuplicate`. |
| `DeleteCategory(ctx, id)` | `ErrInUse` if the category holds an ETF. `ErrNotFound`. |

### Domain

- `TargetTotalBP(categories []Category) int64`, the total of all targets in basis points.

### Page and routes

The routes from the LLD:

```
GET    /categories                list, add form, target total
POST   /categories                add
GET    /categories/{id}/edit      row as form (partial)
GET    /categories/{id}           row as text (partial, cancel)
PUT    /categories/{id}           save
DELETE /categories/{id}           delete
```

- The table shows the name and the target % of each category, with Edit and Delete buttons.
- The add form has a name field and a target % field.
- Delete asks "Delete this category?" first.

### Target total banner

- If the targets do not total 100%, the page shows a warning: "Targets total 95.00%. They must total 100% before the spread can run."
- If they total 100%, the banner is empty.
- Each add, save and delete response also returns the banner as an out-of-band swap, so it updates with the row.

### Messages

| Case | Message |
| --- | --- |
| Name that exists | "A category with this name already exists." |
| Delete of a category with ETFs | "This category still holds ETFs. Move them to another category first." |

## Out of scope

- The spread. M4 uses the targets.

## Acceptance criteria

1. `make check` passes.
2. Store tests cover each method and each named error.
3. Handler tests cover:
   - Add, with the new row in the table body and the banner updated.
   - Add with an empty name and with a target of `101`, each returning `422` and the message.
   - Edit, cancel and save of a row.
   - Delete of an empty category, and the "still holds ETFs" message for a category with an ETF.
   - The banner at 95% and its absence at 100%.
4. In a browser with `make dev`, you can add three categories with 60, 15 and 25%, and the banner disappears after the third.
5. The Categories link in the nav works.

## References

- [PRD: US1 Manage categories](../PRD.md#user-stories)
- [LLD: Pages and routes](../LLD.md#pages-and-routes)
- [LLD: htmx partial updates](../LLD.md#htmx-partial-updates)
- [GP-12 Form foundation](GP-12-form-foundation-DONE.md)

# GP-12 Form foundation

| Field | Value |
| --- | --- |
| Milestone | M3, data entry |
| Status | Open |
| Branch | `GP-12-form-foundation` |
| Depends on | GP-11 |

## Goal

Build the patterns that the categories, ETFs and purchases pages share: partial responses for htmx, validation messages, error display and protection against cross-site requests. GP-13 to GP-15 then only use them.

## Scope

### Full page or partial

- A helper tells an htmx request from a normal request by the `HX-Request` header.
- A page template can define named partials, such as a table row or a table body. A second render helper writes one partial with a given status code.
- A normal request to a page returns the full page. An htmx request returns only the partial.

### htmx settings

- The layout sets `htmx.config.responseHandling` with a `<meta name="htmx-config">` tag:
  - `2xx`: swap.
  - `422`: swap, so a form with its messages replaces the old form.
  - `5xx`: swap, with the target from `HX-Retarget`.
  - Other `4xx`: no swap.
- `serverError` logs the error. For an htmx request, it sets `HX-Retarget: #flash` and `HX-Reswap: innerHTML`, and returns a short error banner. The row on the page stays as it was.

### Form helpers

A small `form` type in `web` reads `r.PostForm` and collects one message for each field that is wrong:

| Helper | Rule | Example message |
| --- | --- | --- |
| `text(name)` | Not empty after trim | "Enter a name." |
| `money(name)` | `value.ParseMoney`, comma or point | "Enter an amount such as 98.45." / "Use a maximum of 4 decimals." |
| `date(name)` | `value.ParseDate` | "Enter a date as YYYY-MM-DD." |
| `wholeNumber(name)` | Digits only | "Enter a whole number." |
| `percent(name)` | 0 to 100, maximum 2 decimals, returned as basis points | "Enter a percentage from 0 to 100." |
| `id(name)` | A positive integer, for a select list | "Select an item." |

The helpers check format only. Each handler adds its own rules, such as "greater than 0" or "not after today".

### Cross-site request protection

- All routes go through `http.CrossOriginProtection` from the standard library.
- It rejects a `POST`, `PUT` or `DELETE` that a page on another site sends from your browser. The app has no login, so without this check any web page that you open on the LAN could change your data.
- `GET` requests are not affected.

### Nav

- A page shows as a link in the nav when its ticket is done. Each of GP-13 to GP-15 sets its own page to ready.

## Out of scope

- The categories, ETFs and purchases pages.

## Acceptance criteria

1. `make check` passes.
2. Tests for each form helper cover a valid value, each kind of wrong value, and the message text.
3. `percent` gives `6000` for `60`, `60.0` and `60,00`, `1250` for `12.5`, and an error for `100.01`, `-1` and `12.345`.
4. A handler test proves that an htmx request gets only the partial, and a normal request gets the full page.
5. A handler test proves that a `500` on an htmx request has `HX-Retarget: #flash` and the error banner.
6. A test proves that a `POST` with `Sec-Fetch-Site: cross-site` is rejected, and a `POST` with `Sec-Fetch-Site: same-origin` is accepted.
7. The layout contains the `htmx-config` meta tag.

## References

- [LLD: Pages and routes](../LLD.md#pages-and-routes)
- [LLD: htmx partial updates](../LLD.md#htmx-partial-updates)
- [LLD: Validation and error display](../LLD.md#validation-and-error-display)

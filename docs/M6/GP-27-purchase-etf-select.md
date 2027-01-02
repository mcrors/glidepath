# GP-27 Show only the ticker in the ETF select of a purchase

| Field | Value |
| --- | --- |
| Milestone | M6, value over time |
| Status | Open |
| Branch | `GP-27-purchase-etf-select` |
| Depends on | GP-15 |

## Goal

Stop the purchase form from moving when the owner selects an ETF. After a selection, the select shows the ticker only.

## Background

Found during the GP-16 data entry on 2026-12-31. The `etf-select` template in `purchases.html` shows each option as `VWCE · name`. The select has no fixed width, so it sizes itself to the text of the selected option. A long ETF name makes the select wider and moves the other inputs. The add form and the inline edit row both use this template.

## Scope

- The open list shows the ticker and the name, so the owner can tell the ETFs apart.
- The closed select shows the ticker only.
- The select keeps the same width for each ETF, in the add form and in the edit row.

A native `<select>` shows the text of the selected option, so the list and the closed select cannot differ in plain HTML. Choose one of these at the start of the ticket:

| Option | Effect | Cost |
| --- | --- | --- |
| Fixed width on the select | The layout stops moving. The closed select shows the ticker and the start of the name, cut off. | One class. No JS. |
| Customizable select: `appearance: base-select` and `<selectedcontent>` | The closed select shows the ticker only, as the goal asks. | Check browser support first. |
| A small script that changes the option text on change | The closed select shows the ticker only, in all browsers. | JS that works around the browser. |

## Out of scope

- The other selects, such as the category select on the ETFs page.

## Acceptance criteria

1. `make check` passes.
2. A handler test shows that each option of the ETF select still holds the ticker and the name.
3. In a browser, a selection of the ETF with the longest name does not move the other inputs, in the add form and in the edit row.
4. After a selection, the closed select shows the ticker only, unless the fixed-width option is chosen.

## References

- [GP-15 Purchases page (US3)](../M3/GP-15-purchases-DONE.md)
- [GP-16 Live data entry and restore test](../M3/GP-16-live-data-entry-DONE.md)

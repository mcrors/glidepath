# GP-20 Theme shades and a light or dark mode button

| Field | Value |
| --- | --- |
| Milestone | M4, spread |
| Status | Done |
| Branch | `GP-20-theme` |
| Depends on | GP-19 |

## Goal

Make the cards and the active nav item easy to see, and let the owner choose light or dark mode in the page.

## Background

In the daisyUI default themes, the page background (`base-200`) and the cards (`base-100`) differ by about 2 points of lightness, in light and in dark mode. The active nav item uses the `neutral` color, at 14% lightness, which is almost the same as the dark nav bar at 25%. A preview page compared three options in each mode, and the owner chose option C for both.

## Scope

### Shades, option C

| Mode | Page (`base-200`) | `base-300` | Cards (`base-100`) |
| --- | --- | --- | --- |
| Light | `oklch(91% 0.012 255)` | `oklch(86% 0.014 255)` | Unchanged, 100% |
| Dark | `oklch(13% 0.01 254)` | `oklch(10% 0.008 254)` | `oklch(28% 0.018 252)` |

- `web/styles/input.css` sets these values with the committed `daisyui-theme.mjs` plugin. The built-in themes keep all other colors.
- The active nav item uses the primary color in both modes.

### Light or dark mode button

- A button with a sun or a moon icon at the right of the nav bar switches the mode.
- `static/theme.js` sets `data-theme` on `<html>` and saves the choice in `localStorage`. Each browser keeps its own choice.
- With no saved choice, the page follows the system setting, as before.
- The layout loads `theme.js` in `<head>` with no `defer`, so a saved choice applies before the page paints. The page does not flash in the other mode.
- This is a front-end change only. No handler or store code changes.

## Out of scope

- A third "system" state for the button. To go back to the system setting, clear the site data in the browser.
- The colors of the ECharts chart. M6 sets them.

## Acceptance criteria

1. `make check` passes.
2. A handler test proves that the layout loads `theme.js` before htmx with no `defer`, and has the button.
3. In a browser, the cards are easy to tell from the page in both modes.
4. In a browser, the active nav item is easy to see in both modes.
5. In a browser, the button switches the mode, and the choice stays after a reload and on other pages.

## References

- [LLD: CSS build](../LLD.md#css-build)

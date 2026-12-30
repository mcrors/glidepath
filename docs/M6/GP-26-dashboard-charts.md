# GP-26 Dashboard tabs and the value chart (US6)

| Field | Value |
| --- | --- |
| Milestone | M6, value over time |
| Status | Open |
| Branch | `GP-26-dashboard-charts` |
| Depends on | GP-25 |

## Goal

Split the dashboard into two views, Figures and Charts, and draw the portfolio value and the cumulative paid in over time on the Charts view.

## Scope

### Tabs

- A tab bar at the top of the dashboard: **Figures** and **Charts**.
- **Figures** is the current dashboard: the stat blocks, the category and ETF tables, and the price status card. Its address stays `/`.
- **Charts** has the value chart. Its address is `/?view=charts`.
- Each tab is a link with `hx-get`, `hx-target="#dashboard-view"` and `hx-push-url="true"`. A click swaps only the view and updates the address bar, so a reload or a bookmark keeps the tab.
- A normal request to either address returns the full page with that view. The server renders only the selected view, so Figures does not load the chart data, and Charts does not calculate the tables.
- An htmx `GET /` still returns the price status card partial, as GP-12 tests.

### Data

- New store method `PriceHistory(ctx) (map[int64][]domain.Price, error)`, from the LLD store list, with each list sorted by date.
- The handler calls `domain.ValueSeries` with "today" in `Europe/Berlin`.
- The handler converts each `Money` value to euros as a JSON number. The float is for display only.
- The template writes the JSON in a `<script type="application/json" id="value-series">` tag. `html/template` escapes it.

### Chart

- ECharts 6.1.0, pinned, committed as `internal/web/static/echarts.min.js`. `make vendor` downloads it.
- `internal/web/static/value-chart.js` reads the JSON tag and draws the chart.
- Two lines on a date axis: **Value**, and **Paid in** as a step line, so a purchase shows as a step.
- A tooltip shows the date, the value, the paid in and the gain for the day under the pointer.
- A `dataZoom` slider under the chart selects a period. The chart starts with the full range.
- The chart follows light and dark mode. It uses the ECharts dark theme in dark mode, and it draws again when the theme button of GP-20 changes the mode.
- The chart draws when the Charts view arrives through htmx, with `htmx.onLoad`, and when the page loads directly on `/?view=charts`.
- The chart resizes with the browser window.
- With no purchases, the Charts view shows "No purchases yet" and no chart.

## Out of scope

- Allocation pie charts. They are in the "Later versions" list and can go on this view later.
- A chart for each ETF or each category.

## Acceptance criteria

1. `make check` passes.
2. Store test for `PriceHistory`: all prices of each ETF, sorted by date.
3. Handler tests cover:
   - `/` shows the Figures view, with the Figures tab active.
   - `/?view=charts` shows the Charts view, with the JSON tag and the scripts, and no stat blocks.
   - An htmx request for each tab returns only the view.
   - The JSON for the PRD September example has the last point with value 199.5 and paid in 200.
   - No purchases.
4. In a browser with `make dev` and your test data:
   - The tabs switch the view, and the address bar follows.
   - The chart shows two lines, the tooltip, and the zoom slider.
   - The theme button redraws the chart in the other mode.

## References

- [PRD: US6 View value over time](../PRD.md#user-stories)
- [LLD: Chart](../LLD.md#chart)
- [LLD: Store](../LLD.md#store)
- [GP-20 Theme shades and a light or dark mode button](../M4/GP-20-theme-DONE.md)
- [GP-25 Domain value series](GP-25-domain-value-series.md)

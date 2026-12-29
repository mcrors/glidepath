# GP-1 Go module, Makefile and value package

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Open |
| Branch | `GP-1-go-module-and-value` |
| Depends on | None |

## Goal

Start the Go module and build the `value` package. `Money` and `Date` are the base types for every other package, so they come first.

## Scope

### Module and Makefile

- `go.mod` with the module path `github.com/mcrors/glidepath` and the Go version `1.27`.
- `Makefile` with these targets:
  - `test`: runs `go test ./...`. This is the fast target for use during development.
  - `check`: runs `go vet ./...` and `go test -race ./...`. Run it before a commit.
  - `build`: runs `go build ./...`. GP-3 adds the `css` step to it.
- `.gitignore` additions: `bin/`.

### `internal/value`: `Money`

- `type Money int64`. The unit is 1/10,000 EUR.
- `ParseMoney(s string) (Money, error)`:
  - Accepts a comma or a point as the decimal mark.
  - Accepts a maximum of 4 decimals.
  - Rejects thousands separators, a sign other than a leading minus, and empty input.
- `Format(places int) string`. Rounds half away from zero to `places` decimals. The output has a point as the decimal mark and no currency symbol. The web layer adds the symbol.
- `Times(units int64) Money`. For units × price.
- `MulDiv(m Money, num, den int64) Money`. Calculates `m × num ÷ den` and rounds down. It uses `math/bits` for a 128-bit product, so a large amount times a large gap cannot overflow. The spread uses it for the share of each category.
- `Scan` and `Value`, so SQLite reads and writes `Money` as an INTEGER.

### `internal/value`: `Date`

- `type Date struct` with the year, the month and the day. It has no time and no time zone.
- `ParseDate(s string) (Date, error)`. Accepts `YYYY-MM-DD` only. Rejects dates that do not exist, such as `2027-02-30`.
- `String() string`. Returns `YYYY-MM-DD`.
- `AddDays(n int) Date`, `Before(Date) bool`, `After(Date) bool`, `Compare(Date) int`.
- `Today(loc *time.Location) Date`. The only function in the package that reads the clock.
- `Scan` and `Value`, so SQLite reads and writes `Date` as TEXT.

## Out of scope

- Basis points. They are plain `int64` values in `domain`.
- Currency symbols and thousands separators in the output. The web layer adds them.

## Acceptance criteria

1. `make test` and `make check` pass.
2. Table tests for `ParseMoney` cover:
   - `98.4567` and `98,4567` give `984567`.
   - `1000` gives `10000000`.
   - `1.000,50`, `1,000.50`, `98.45678`, `abc` and an empty string give an error.
3. Table tests for `Format` cover rounding half away from zero, for positive and negative values.
4. Tests for `MulDiv` include the PRD spread shares: €1,000 × 150 ÷ 1,400 gives €107.1428, and €1,000 × 1,250 ÷ 1,400 gives €892.8571. A test with values near the `int64` limit proves that the product does not overflow.
5. Table tests for `ParseDate` reject `2027-02-30`, `2026-1-5` and `05-01-2026`.
6. `AddDays` crosses a month end, a year end and 29 February 2028 correctly.
7. A fuzz test checks that `Format(4)` then `ParseMoney` gives the same `Money` back.
8. A round trip through `Value` and `Scan` gives the same `Money` and the same `Date` back.

## References

- [LLD: Money and price representation](../LLD.md#money-and-price-representation)
- [LLD: Date and time zone handling](../LLD.md#date-and-time-zone-handling)
- [LLD: Go package layout](../LLD.md#go-package-layout)
- [LLD: Validation and error display](../LLD.md#validation-and-error-display)
- [LLD: Test strategy](../LLD.md#test-strategy)

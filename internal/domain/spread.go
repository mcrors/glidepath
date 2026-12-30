package domain

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mcrors/glidepath/internal/value"
)

// fullTargetBP is 100% in basis points.
const fullTargetBP = 10000

// WarningNoUnits is the warning of a spread in which the amount buys no
// units.
const WarningNoUnits = "The amount buys no units."

// SpreadLine is the suggestion for one category: units of its default ETF.
type SpreadLine struct {
	CategoryID int64
	ETFID      int64
	Units      int64
	Price      Price       // the close used, with its date
	Cost       value.Money // Units × Price.Close
}

// SpreadResult is the suggestion for one amount.
type SpreadResult struct {
	Lines    []SpreadLine // one line for each category with a default ETF
	Leftover value.Money
	Warnings []string
}

// ProblemKind is the kind of a problem that stops a spread.
type ProblemKind int

const (
	ProblemAmount    ProblemKind = iota + 1 // the amount is zero or less
	ProblemTargets                          // the targets do not total 100%
	ProblemNoDefault                        // a category with a target has no default ETF
	ProblemNoPrice                          // an ETF that the spread needs has no stored price
)

// SpreadProblem is one problem, with the IDs the page needs for a link.
type SpreadProblem struct {
	Kind       ProblemKind
	CategoryID int64 // ProblemNoDefault, and ProblemNoPrice for a default ETF
	ETFID      int64 // ProblemNoPrice
	TotalBP    int64 // ProblemTargets: the total of the targets
}

// SpreadError holds all problems that stop a spread, so the owner can fix
// them in one visit.
type SpreadError struct {
	Problems []SpreadProblem
}

func (e *SpreadError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, p := range e.Problems {
		switch p.Kind {
		case ProblemAmount:
			parts = append(parts, "the amount is zero or less")
		case ProblemTargets:
			parts = append(parts, fmt.Sprintf("the targets total %d bp, not %d", p.TotalBP, fullTargetBP))
		case ProblemNoDefault:
			parts = append(parts, fmt.Sprintf("category %d has no default ETF", p.CategoryID))
		case ProblemNoPrice:
			parts = append(parts, fmt.Sprintf("ETF %d has no stored price", p.ETFID))
		}
	}
	return "spread: " + strings.Join(parts, "; ")
}

// UnitsHeld totals the units of each ETF over all purchases. An ETF with no
// purchases has no entry.
func UnitsHeld(purchases []Purchase) map[int64]int64 {
	units := make(map[int64]int64)
	for _, p := range purchases {
		units[p.ETFID] += p.Units
	}
	return units
}

// spreadCategory is the working state of one category in a spread.
type spreadCategory struct {
	id     int64
	etfID  int64 // the default ETF
	price  Price
	target value.Money // the target value at the new total
	value  value.Money // the current value
	units  int64       // units bought in this spread
}

func (c *spreadCategory) cost() value.Money { return c.price.Close.Times(c.units) }

// gap is how far the category is below target, with the units bought in
// this spread included.
func (c *spreadCategory) gap() value.Money { return c.target - c.value - c.cost() }

// Spread splits amount over the categories with buys only, as the PRD and
// LLD item 6 describe. It returns a *SpreadError with all problems if it
// cannot calculate a spread.
func Spread(
	amount value.Money,
	categories []Category,
	etfs []ETF,
	units map[int64]int64,
	latest map[int64]Price,
) (SpreadResult, error) {
	defaults := make(map[int64]ETF)
	for _, e := range etfs {
		if e.IsDefault {
			defaults[e.CategoryID] = e
		}
	}
	values, unpriced := categoryValues(etfs, units, latest)

	if problems := spreadProblems(amount, categories, defaults, latest, unpriced); len(problems) > 0 {
		return SpreadResult{}, &SpreadError{Problems: problems}
	}

	var currentTotal value.Money
	for _, v := range values {
		currentTotal += v
	}
	newTotal := currentTotal + amount

	// Steps 1 to 3: the target, the current value and the gap of each
	// category with a default ETF.
	var cats []*spreadCategory
	for _, c := range categories {
		d, ok := defaults[c.ID]
		if !ok {
			continue // a 0% category with no ETFs
		}
		cats = append(cats, &spreadCategory{
			id:     c.ID,
			etfID:  d.ID,
			price:  latest[d.ID],
			target: value.MulDiv(newTotal, c.TargetBP, fullTargetBP),
			value:  values[c.ID],
		})
	}

	// Steps 4 and 5: split the amount in proportion to the positive gaps,
	// and buy the whole units that each share covers.
	var gapTotal value.Money
	for _, c := range cats {
		if c.gap() > 0 {
			gapTotal += c.gap()
		}
	}
	if gapTotal > 0 {
		shares := make([]value.Money, len(cats))
		for i, c := range cats {
			if g := c.gap(); g > 0 {
				shares[i] = value.MulDiv(amount, int64(g), int64(gapTotal))
			}
		}
		for i, c := range cats {
			c.units = int64(shares[i] / c.price.Close)
		}
	}

	leftover := amount
	for _, c := range cats {
		leftover -= c.cost()
	}
	leftover = leftoverPass(cats, leftover)

	result := SpreadResult{Leftover: leftover}
	var bought int64
	for _, c := range cats {
		result.Lines = append(result.Lines, SpreadLine{
			CategoryID: c.id, ETFID: c.etfID, Units: c.units, Price: c.price, Cost: c.cost(),
		})
		bought += c.units
	}
	if bought == 0 {
		result.Warnings = append(result.Warnings, WarningNoUnits)
	}
	return result, nil
}

// categoryValues returns the current value of each category: the units of
// all its ETFs, not only the default, × their latest close. It also
// returns the IDs of the ETFs with units but no price, in the order of
// etfs. Performance uses it too.
func categoryValues(etfs []ETF, units map[int64]int64, latest map[int64]Price) (map[int64]value.Money, []int64) {
	values := make(map[int64]value.Money)
	var unpriced []int64
	for _, e := range etfs {
		n := units[e.ID]
		if n == 0 {
			continue
		}
		p, ok := latest[e.ID]
		if !ok {
			unpriced = append(unpriced, e.ID)
			continue
		}
		values[e.CategoryID] += p.Close.Times(n)
	}
	return values, unpriced
}

// spreadProblems returns the problems of LLD item 6e, in a fixed order.
func spreadProblems(
	amount value.Money,
	categories []Category,
	defaults map[int64]ETF,
	latest map[int64]Price,
	unpriced []int64,
) []SpreadProblem {
	var problems []SpreadProblem
	if amount <= 0 {
		problems = append(problems, SpreadProblem{Kind: ProblemAmount})
	}
	if total := TargetTotalBP(categories); total != fullTargetBP {
		problems = append(problems, SpreadProblem{Kind: ProblemTargets, TotalBP: total})
	}

	reported := make(map[int64]bool) // ETF IDs with a ProblemNoPrice
	for _, c := range categories {
		if c.TargetBP == 0 {
			continue
		}
		d, ok := defaults[c.ID]
		switch {
		case !ok:
			problems = append(problems, SpreadProblem{Kind: ProblemNoDefault, CategoryID: c.ID})
		case !hasPrice(latest, d.ID):
			problems = append(problems, SpreadProblem{Kind: ProblemNoPrice, CategoryID: c.ID, ETFID: d.ID})
			reported[d.ID] = true
		}
	}
	for _, id := range unpriced {
		if !reported[id] {
			problems = append(problems, SpreadProblem{Kind: ProblemNoPrice, ETFID: id})
			reported[id] = true
		}
	}
	return problems
}

func hasPrice(latest map[int64]Price, etfID int64) bool {
	_, ok := latest[etfID]
	return ok
}

// leftoverPass spends the leftover one unit at a time, rule B of LLD item
// 6c. It sorts the categories with a gap greater than zero by gap, largest
// first, and the lower ID first on a tie. It buys one unit in the first
// one whose price the leftover covers, and repeats. It stops when no
// category below target has a unit that fits. It returns the new leftover.
func leftoverPass(cats []*spreadCategory, leftover value.Money) value.Money {
	for {
		var below []*spreadCategory
		for _, c := range cats {
			if c.gap() > 0 {
				below = append(below, c)
			}
		}
		sort.Slice(below, func(i, j int) bool {
			if below[i].gap() != below[j].gap() {
				return below[i].gap() > below[j].gap()
			}
			return below[i].id < below[j].id
		})

		bought := false
		for _, c := range below {
			if c.price.Close <= leftover {
				c.units++
				leftover -= c.price.Close
				bought = true
				break
			}
		}
		if !bought {
			return leftover
		}
	}
}

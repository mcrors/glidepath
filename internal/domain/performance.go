package domain

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/mcrors/glidepath/internal/value"
)

// Figures compare what the owner paid in with what it is worth now.
type Figures struct {
	PaidIn    value.Money // Σ (units × price + fee)
	Value     value.Money // units held × latest close
	Gain      value.Money // Value − PaidIn
	GainBP    int64       // Gain ÷ PaidIn, in basis points: −25 = −0.25%
	HasGainBP bool        // false when PaidIn is zero, and GainBP has no meaning
}

// CategoryPerformance is the performance of one category, with its share
// of the total value against its target.
type CategoryPerformance struct {
	CategoryID int64
	Figures
	AllocationBP  int64 // Value ÷ total value, in basis points
	HasAllocation bool  // false when the total value is zero
	TargetBP      int64
}

// ETFPerformance is the performance of one ETF.
type ETFPerformance struct {
	ETFID int64
	Units int64
	Price Price // latest close and its date
	Figures
}

// Performance is the performance of the whole portfolio.
type Performance struct {
	Total      Figures
	Categories []CategoryPerformance // in the order of the categories
	ETFs       []ETFPerformance      // ETFs with purchases, in the order of the ETFs
}

// PerformanceError means that some ETFs have units but no stored price,
// so their value is unknown.
type PerformanceError struct {
	ETFIDs []int64
}

func (e *PerformanceError) Error() string {
	ids := make([]string, len(e.ETFIDs))
	for i, id := range e.ETFIDs {
		ids[i] = fmt.Sprint(id)
	}
	return "performance: no stored price for ETF " + strings.Join(ids, ", ")
}

// CalcPerformance calculates paid in, value and gain for the total, each
// category and each ETF, and the allocation of each category, as LLD
// item 7a describes. It returns a *PerformanceError if an ETF with units
// has no stored price.
func CalcPerformance(
	categories []Category,
	etfs []ETF,
	purchases []Purchase,
	latest map[int64]Price,
) (Performance, error) {
	units := UnitsHeld(purchases)
	values, unpriced := categoryValues(etfs, units, latest)
	if len(unpriced) > 0 {
		return Performance{}, &PerformanceError{ETFIDs: unpriced}
	}

	paidIn := make(map[int64]value.Money) // by ETF ID
	for _, p := range purchases {
		paidIn[p.ETFID] += p.Price.Times(p.Units) + p.Fee
	}

	var perf Performance
	categoryPaidIn := make(map[int64]value.Money)
	for _, e := range etfs {
		if _, bought := paidIn[e.ID]; !bought {
			continue
		}
		var v value.Money
		price, hasPrice := latest[e.ID]
		if hasPrice {
			v = price.Close.Times(units[e.ID])
		}
		perf.ETFs = append(perf.ETFs, ETFPerformance{
			ETFID:   e.ID,
			Units:   units[e.ID],
			Price:   price,
			Figures: newFigures(paidIn[e.ID], v),
		})
		categoryPaidIn[e.CategoryID] += paidIn[e.ID]
	}

	var totalPaidIn, totalValue value.Money
	for _, c := range categories {
		totalPaidIn += categoryPaidIn[c.ID]
		totalValue += values[c.ID]
	}
	perf.Total = newFigures(totalPaidIn, totalValue)

	for _, c := range categories {
		cp := CategoryPerformance{
			CategoryID: c.ID,
			Figures:    newFigures(categoryPaidIn[c.ID], values[c.ID]),
			TargetBP:   c.TargetBP,
		}
		if totalValue > 0 {
			cp.AllocationBP = ratioBP(values[c.ID], totalValue)
			cp.HasAllocation = true
		}
		perf.Categories = append(perf.Categories, cp)
	}
	return perf, nil
}

func newFigures(paidIn, v value.Money) Figures {
	f := Figures{PaidIn: paidIn, Value: v, Gain: v - paidIn}
	if paidIn != 0 {
		f.GainBP = ratioBP(f.Gain, paidIn)
		f.HasGainBP = true
	}
	return f
}

// ratioBP returns num ÷ den in basis points, rounded half away from zero.
// den must not be zero. big.Int keeps num × 10000 from an overflow.
func ratioBP(num, den value.Money) int64 {
	n := new(big.Int).Mul(big.NewInt(int64(num)), big.NewInt(fullTargetBP))
	d := big.NewInt(int64(den))
	q, r := new(big.Int).QuoRem(n, d, new(big.Int)) // q rounds toward zero

	twiceR := new(big.Int).Abs(new(big.Int).Lsh(r, 1))
	if twiceR.Cmp(new(big.Int).Abs(d)) >= 0 {
		if (n.Sign() < 0) != (d.Sign() < 0) {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q.Int64()
}

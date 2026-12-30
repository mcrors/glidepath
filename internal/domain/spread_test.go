package domain

import (
	"errors"
	"reflect"
	"testing"

	"github.com/mcrors/glidepath/internal/value"
)

func eur(t testing.TB, s string) value.Money {
	t.Helper()
	m, err := value.ParseMoney(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

var priceDate = func() value.Date {
	d, err := value.ParseDate("2026-12-29")
	if err != nil {
		panic(err)
	}
	return d
}()

// portfolio builds the inputs of Spread: one category for each entry, each
// with one default ETF that has the same ID as the category.
type portfolio struct {
	categories []Category
	etfs       []ETF
	units      map[int64]int64
	latest     map[int64]Price
}

type holding struct {
	name     string
	targetBP int64
	price    value.Money
	units    int64
}

func newPortfolio(hs ...holding) portfolio {
	p := portfolio{units: map[int64]int64{}, latest: map[int64]Price{}}
	for i, h := range hs {
		id := int64(i + 1)
		p.categories = append(p.categories, Category{ID: id, Name: h.name, TargetBP: h.targetBP})
		p.etfs = append(p.etfs, ETF{ID: id, CategoryID: id, IsDefault: true})
		if h.units > 0 {
			p.units[id] = h.units
		}
		p.latest[id] = Price{Date: priceDate, Close: h.price}
	}
	return p
}

func (p portfolio) spread(amount value.Money) (SpreadResult, error) {
	return Spread(amount, p.categories, p.etfs, p.units, p.latest)
}

// prdExample is the PRD example: targets 60/15/25, current values €7,000,
// €1,500 and €1,500, with unit prices of €100, €30 and €50.
func prdExample(t *testing.T) portfolio {
	return newPortfolio(
		holding{"Whole market", 6000, eur(t, "100"), 70},
		holding{"Small cap", 1500, eur(t, "30"), 50},
		holding{"Bonds", 2500, eur(t, "50"), 30},
	)
}

func TestSpreadPRDExample(t *testing.T) {
	got, err := prdExample(t).spread(eur(t, "1000"))
	if err != nil {
		t.Fatal(err)
	}
	p := func(s string) Price { return Price{Date: priceDate, Close: eur(t, s)} }
	want := SpreadResult{
		Lines: []SpreadLine{
			{CategoryID: 1, ETFID: 1, Units: 0, Price: p("100"), Cost: 0},
			// Share €107.1428 buys 3 units at €30.
			{CategoryID: 2, ETFID: 2, Units: 3, Price: p("30"), Cost: eur(t, "90")},
			// Share €892.8571 buys 17 units at €50. €60 is left, and bonds
			// have the larger gap (€400 against €60), so the leftover pass
			// buys one more bond unit.
			{CategoryID: 3, ETFID: 3, Units: 18, Price: p("50"), Cost: eur(t, "900")},
		},
		Leftover: eur(t, "10"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Spread =\n%+v\nwant\n%+v", got, want)
	}
}

// cat returns a working category for the leftover pass tests.
func cat(t *testing.T, id int64, gap, price string) *spreadCategory {
	return &spreadCategory{id: id, target: eur(t, gap), price: Price{Close: eur(t, price)}}
}

func TestLeftoverPassRuleB(t *testing.T) {
	// The LLD example: €60 left. Bonds have the largest gap, with a unit
	// at €110. Small cap is below target, with a unit at €40.
	bonds := cat(t, 3, "500", "110")
	small := cat(t, 2, "100", "40")
	left := leftoverPass([]*spreadCategory{bonds, small}, eur(t, "60"))

	if bonds.units != 0 || small.units != 1 || left != eur(t, "20") {
		t.Errorf("bonds %d, small cap %d, leftover %s; want 0, 1, 20.00", bonds.units, small.units, left.Format(2))
	}
}

func TestLeftoverPassTieGoesToLowerID(t *testing.T) {
	a := cat(t, 2, "100", "50")
	b := cat(t, 1, "100", "50")
	leftoverPass([]*spreadCategory{a, b}, eur(t, "50"))
	if b.units != 1 || a.units != 0 {
		t.Errorf("ID 1 got %d units, ID 2 got %d; want the unit for ID 1", b.units, a.units)
	}
}

func TestLeftoverPassSkipsCategoriesAboveTarget(t *testing.T) {
	above := cat(t, 1, "0", "1") // a gap of zero, and a unit that fits
	above.value = eur(t, "10")   // now above target
	below := cat(t, 2, "30", "50")
	left := leftoverPass([]*spreadCategory{above, below}, eur(t, "40"))
	if above.units != 0 || below.units != 0 || left != eur(t, "40") {
		t.Errorf("above %d, below %d, leftover %s; want no buys", above.units, below.units, left.Format(2))
	}
}

func TestLeftoverPassRecalculatesGaps(t *testing.T) {
	// After 2 units, A's gap (€20) is below B's (€30), so the third unit
	// goes to B.
	a := cat(t, 1, "60", "20")
	b := cat(t, 2, "30", "20")
	left := leftoverPass([]*spreadCategory{a, b}, eur(t, "60"))
	if a.units != 2 || b.units != 1 || left != 0 {
		t.Errorf("A %d, B %d, leftover %s; want 2, 1, 0.00", a.units, b.units, left.Format(2))
	}
}

func TestSpreadBuysNoUnits(t *testing.T) {
	got, err := prdExample(t).spread(eur(t, "20"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range got.Lines {
		if l.Units != 0 {
			t.Errorf("category %d got %d units, want 0", l.CategoryID, l.Units)
		}
	}
	if got.Leftover != eur(t, "20") || !reflect.DeepEqual(got.Warnings, []string{WarningNoUnits}) {
		t.Errorf("leftover %s, warnings %v", got.Leftover.Format(2), got.Warnings)
	}
}

func TestSpreadSkipsZeroCategoryWithNoETFs(t *testing.T) {
	p := prdExample(t)
	p.categories = append(p.categories, Category{ID: 9, Name: "Gold", TargetBP: 0})
	got, err := p.spread(eur(t, "1000"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 3 {
		t.Errorf("%d lines, want 3: the 0%% category with no ETFs has no line", len(got.Lines))
	}
}

func TestSpreadCountsAllETFsOfACategory(t *testing.T) {
	// A second whole-market ETF that is not the default adds €2,000 to
	// whole market, so it is further above target and still gets nothing.
	p := prdExample(t)
	p.etfs = append(p.etfs, ETF{ID: 4, CategoryID: 1})
	p.units[4] = 20
	p.latest[4] = Price{Date: priceDate, Close: eur(t, "100")}

	values, unpriced := categoryValues(p.etfs, p.units, p.latest)
	if values[1] != eur(t, "9000") || len(unpriced) != 0 {
		t.Errorf("whole market value %s, unpriced %v; want 9000.00 and none", values[1].Format(2), unpriced)
	}
}

func problems(t *testing.T, err error) []SpreadProblem {
	t.Helper()
	var se *SpreadError
	if !errors.As(err, &se) {
		t.Fatalf("error = %v, want a *SpreadError", err)
	}
	return se.Problems
}

func TestSpreadProblems(t *testing.T) {
	t.Run("amount", func(t *testing.T) {
		for _, amount := range []string{"0", "-5"} {
			_, err := prdExample(t).spread(eur(t, amount))
			want := []SpreadProblem{{Kind: ProblemAmount}}
			if got := problems(t, err); !reflect.DeepEqual(got, want) {
				t.Errorf("amount %s: problems %+v, want %+v", amount, got, want)
			}
		}
	})

	t.Run("targets", func(t *testing.T) {
		p := prdExample(t)
		p.categories[2].TargetBP = 2000
		_, err := p.spread(eur(t, "1000"))
		want := []SpreadProblem{{Kind: ProblemTargets, TotalBP: 9500}}
		if got := problems(t, err); !reflect.DeepEqual(got, want) {
			t.Errorf("problems %+v, want %+v", got, want)
		}
	})

	t.Run("no default", func(t *testing.T) {
		p := prdExample(t)
		p.etfs[1].IsDefault = false
		_, err := p.spread(eur(t, "1000"))
		want := []SpreadProblem{{Kind: ProblemNoDefault, CategoryID: 2}}
		if got := problems(t, err); !reflect.DeepEqual(got, want) {
			t.Errorf("problems %+v, want %+v", got, want)
		}
	})

	t.Run("default ETF has no price", func(t *testing.T) {
		p := prdExample(t)
		delete(p.latest, 3) // bonds: a default ETF with units, reported once
		_, err := p.spread(eur(t, "1000"))
		want := []SpreadProblem{{Kind: ProblemNoPrice, CategoryID: 3, ETFID: 3}}
		if got := problems(t, err); !reflect.DeepEqual(got, want) {
			t.Errorf("problems %+v, want %+v", got, want)
		}
	})

	t.Run("ETF with units has no price", func(t *testing.T) {
		p := prdExample(t)
		p.etfs = append(p.etfs, ETF{ID: 4, CategoryID: 1}) // not the default
		p.units[4] = 5
		_, err := p.spread(eur(t, "1000"))
		want := []SpreadProblem{{Kind: ProblemNoPrice, ETFID: 4}}
		if got := problems(t, err); !reflect.DeepEqual(got, want) {
			t.Errorf("problems %+v, want %+v", got, want)
		}
	})

	t.Run("three at once", func(t *testing.T) {
		p := prdExample(t)
		p.categories[0].TargetBP = 5000
		p.etfs[1].IsDefault = false
		delete(p.latest, 3)
		_, err := p.spread(0)
		want := []SpreadProblem{
			{Kind: ProblemAmount},
			{Kind: ProblemTargets, TotalBP: 9000},
			{Kind: ProblemNoDefault, CategoryID: 2},
			{Kind: ProblemNoPrice, CategoryID: 3, ETFID: 3},
		}
		if got := problems(t, err); !reflect.DeepEqual(got, want) {
			t.Errorf("problems\n%+v\nwant\n%+v", got, want)
		}
		if err.Error() == "" {
			t.Error("empty error text")
		}
	})
}

func TestUnitsHeld(t *testing.T) {
	got := UnitsHeld([]Purchase{
		{ETFID: 1, Units: 10},
		{ETFID: 2, Units: 3},
		{ETFID: 1, Units: 5},
	})
	want := map[int64]int64{1: 15, 2: 3}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("UnitsHeld = %v, want %v", got, want)
	}
	if _, ok := got[3]; ok {
		t.Error("an ETF with no purchases has an entry")
	}
}

// FuzzSpread checks the invariants of the LLD test strategy with random
// amounts, holdings, prices and targets.
func FuzzSpread(f *testing.F) {
	f.Add(int64(10000000), uint32(1000000), uint32(300000), uint32(500000), uint16(70), uint16(50), uint16(30), uint16(6000), uint16(1500))
	f.Add(int64(1), uint32(1), uint32(1), uint32(1), uint16(0), uint16(0), uint16(0), uint16(10000), uint16(0))
	f.Add(int64(999999999), uint32(4294967295), uint32(7), uint32(123456), uint16(65535), uint16(0), uint16(1), uint16(3333), uint16(3333))

	f.Fuzz(func(t *testing.T, amount int64, p1, p2, p3 uint32, u1, u2, u3, t1, t2 uint16) {
		if amount <= 0 || amount > 1e12 { // up to €100 million
			return
		}
		// Targets that total 100%.
		bp1 := int64(t1) % (fullTargetBP + 1)
		bp2 := int64(t2) % (fullTargetBP - bp1 + 1)
		bp3 := fullTargetBP - bp1 - bp2
		// Prices from €0.0001 to about €429,496.
		pr := func(p uint32) value.Money { return value.Money(p) + 1 }

		pf := newPortfolio(
			holding{"A", bp1, pr(p1), int64(u1)},
			holding{"B", bp2, pr(p2), int64(u2)},
			holding{"C", bp3, pr(p3), int64(u3)},
		)
		got, err := pf.spread(value.Money(amount))
		if err != nil {
			t.Fatalf("Spread: %v", err)
		}

		values, _ := categoryValues(pf.etfs, pf.units, pf.latest)
		var current value.Money
		for _, v := range values {
			current += v
		}
		newTotal := current + value.Money(amount)

		var cost value.Money
		for _, l := range got.Lines {
			cost += l.Cost
		}
		// 1. The total cost is never more than the amount.
		if cost > value.Money(amount) || got.Leftover != value.Money(amount)-cost {
			t.Fatalf("cost %d, leftover %d, amount %d", cost, got.Leftover, amount)
		}
		for i, l := range got.Lines {
			c := pf.categories[i]
			target := value.MulDiv(newTotal, c.TargetBP, fullTargetBP)
			startGap := target - values[c.ID]
			// 2. No category with a gap of zero or less at the start gets
			// units.
			if startGap <= 0 && l.Units != 0 {
				t.Fatalf("category %d had gap %d and got %d units", c.ID, startGap, l.Units)
			}
			// 3. The leftover is less than the unit price of each category
			// still below target.
			if target-values[c.ID]-l.Cost > 0 && got.Leftover >= l.Price.Close {
				t.Fatalf("category %d is below target, its unit costs %d, and %d is left", c.ID, l.Price.Close, got.Leftover)
			}
		}
	})
}

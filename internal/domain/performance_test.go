package domain

import (
	"errors"
	"reflect"
	"testing"

	"github.com/mcrors/glidepath/internal/value"
)

func buy(t *testing.T, etfID, units int64, price, fee string) Purchase {
	return Purchase{ETFID: etfID, Units: units, Price: eur(t, price), Fee: eur(t, fee)}
}

func closeAt(t *testing.T, price string) Price {
	return Price{Date: priceDate, Close: eur(t, price)}
}

func TestPerformancePRDSeptemberExample(t *testing.T) {
	// The PRD example with whole units: €100 in March, €100 in July with
	// a €1 fee, and a close of €5.25 in September.
	got, err := CalcPerformance(
		[]Category{{ID: 1, Name: "Whole market", TargetBP: 10000}},
		[]ETF{{ID: 1, CategoryID: 1, IsDefault: true}},
		[]Purchase{
			buy(t, 1, 20, "5.00", "0"),
			buy(t, 1, 18, "5.50", "1"),
		},
		map[int64]Price{1: closeAt(t, "5.25")},
	)
	if err != nil {
		t.Fatal(err)
	}
	want := Figures{
		PaidIn:    eur(t, "200"),
		Value:     eur(t, "199.50"),
		Gain:      eur(t, "-0.50"),
		GainBP:    -25,
		HasGainBP: true,
	}
	if got.Total != want {
		t.Errorf("Total = %+v, want %+v", got.Total, want)
	}
	if e := got.ETFs[0]; e.Units != 38 || e.Figures != want || e.Price != closeAt(t, "5.25") {
		t.Errorf("ETF = %+v", e)
	}
	if c := got.Categories[0]; c.Figures != want || c.AllocationBP != 10000 || !c.HasAllocation {
		t.Errorf("Category = %+v", c)
	}
}

func TestPerformanceCategoriesAndETFs(t *testing.T) {
	categories := []Category{
		{ID: 1, Name: "Whole market", TargetBP: 6000},
		{ID: 2, Name: "Small cap", TargetBP: 1500},
		{ID: 3, Name: "Bonds", TargetBP: 2500},
	}
	etfs := []ETF{
		{ID: 1, CategoryID: 1, IsDefault: true},
		{ID: 2, CategoryID: 1},                  // a second whole-market ETF
		{ID: 3, CategoryID: 2, IsDefault: true}, // small cap
		{ID: 4, CategoryID: 3, IsDefault: true}, // bonds
		{ID: 5, CategoryID: 3},                  // no purchases
	}
	purchases := []Purchase{
		buy(t, 1, 40, "100", "2"),  // paid €4,002
		buy(t, 2, 30, "100", "0"),  // paid €3,000
		buy(t, 3, 50, "30", "1.5"), // paid €1,501.50
		buy(t, 4, 30, "50", "0"),   // paid €1,500
	}
	latest := map[int64]Price{
		1: closeAt(t, "110"), // €4,400
		2: closeAt(t, "90"),  // €2,700
		3: closeAt(t, "33"),  // €1,650
		4: closeAt(t, "50"),  // €1,500
		5: closeAt(t, "20"),
	}

	got, err := CalcPerformance(categories, etfs, purchases, latest)
	if err != nil {
		t.Fatal(err)
	}

	// Total: paid €10,003.50, value €10,250.
	if got.Total.PaidIn != eur(t, "10003.50") || got.Total.Value != eur(t, "10250") ||
		got.Total.Gain != eur(t, "246.50") || got.Total.GainBP != 246 {
		t.Errorf("Total = %+v", got.Total)
	}

	type catWant struct {
		paidIn, value, gain string
		gainBP, allocBP     int64
	}
	wantCats := []catWant{
		{"7002", "7100", "98", 140, 6927},        // 98 ÷ 7002 = 1.3996%; 7100 ÷ 10250 = 69.268%
		{"1501.50", "1650", "148.50", 989, 1610}, // 148.5 ÷ 1501.5 = 9.89%; 16.098%
		{"1500", "1500", "0", 0, 1463},           // 14.634%
	}
	var allocTotal int64
	for i, w := range wantCats {
		c := got.Categories[i]
		if c.CategoryID != categories[i].ID || c.TargetBP != categories[i].TargetBP ||
			c.PaidIn != eur(t, w.paidIn) || c.Value != eur(t, w.value) || c.Gain != eur(t, w.gain) ||
			c.GainBP != w.gainBP || c.AllocationBP != w.allocBP || !c.HasAllocation || !c.HasGainBP {
			t.Errorf("category %d = %+v, want %+v", c.CategoryID, c, w)
		}
		allocTotal += c.AllocationBP
	}
	if allocTotal < 9998 || allocTotal > 10002 {
		t.Errorf("allocations total %d bp, want 10000 within rounding", allocTotal)
	}

	// ETF 5 has no purchases, so it is left out.
	var ids []int64
	for _, e := range got.ETFs {
		ids = append(ids, e.ETFID)
	}
	if !reflect.DeepEqual(ids, []int64{1, 2, 3, 4}) {
		t.Errorf("ETF IDs = %v, want [1 2 3 4]", ids)
	}
	if e := got.ETFs[1]; e.Units != 30 || e.Value != eur(t, "2700") || e.Gain != eur(t, "-300") || e.GainBP != -1000 {
		t.Errorf("ETF 2 = %+v, want a loss of €300, -10%%", e)
	}
}

func TestRatioBP(t *testing.T) {
	tests := []struct {
		num, den value.Money
		want     int64
	}{
		{1, 3, 3333},
		{2, 3, 6667},
		{-1, 8, -1250},
		{1, 20000, 1},   // 0.5 bp rounds away from zero
		{-1, 20000, -1}, // -0.5 bp rounds away from zero
		{1, 40000, 0},   // 0.25 bp
		{-1, 40000, 0},
		{3, 40000, 1},     // 0.75 bp
		{-50, 2000000, 0}, // -0.25 bp
		{9223372036854775807, 9223372036854775807, 10000}, // no overflow
	}
	for _, tt := range tests {
		if got := ratioBP(tt.num, tt.den); got != tt.want {
			t.Errorf("ratioBP(%d, %d) = %d, want %d", tt.num, tt.den, got, tt.want)
		}
	}
}

func TestPerformanceWithNoPaidIn(t *testing.T) {
	got, err := CalcPerformance(
		[]Category{{ID: 1, TargetBP: 6000}, {ID: 2, TargetBP: 4000}},
		[]ETF{{ID: 1, CategoryID: 1, IsDefault: true}, {ID: 2, CategoryID: 2, IsDefault: true}},
		[]Purchase{buy(t, 1, 10, "100", "0")},
		map[int64]Price{1: closeAt(t, "100"), 2: closeAt(t, "50")},
	)
	if err != nil {
		t.Fatal(err)
	}
	// Category 2 has no purchases: no gain %, and an allocation of 0.
	c := got.Categories[1]
	if c.HasGainBP || c.PaidIn != 0 || c.Value != 0 || !c.HasAllocation || c.AllocationBP != 0 {
		t.Errorf("category with no purchases = %+v", c)
	}
}

func TestPerformanceWithNoPurchases(t *testing.T) {
	got, err := CalcPerformance(
		[]Category{{ID: 1, TargetBP: 10000}},
		[]ETF{{ID: 1, CategoryID: 1, IsDefault: true}},
		nil,
		map[int64]Price{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total.HasGainBP || got.Total != (Figures{}) {
		t.Errorf("Total = %+v, want zero figures with no gain %%", got.Total)
	}
	if c := got.Categories[0]; c.HasAllocation {
		t.Errorf("with a total value of zero, HasAllocation = true: %+v", c)
	}
	if len(got.ETFs) != 0 {
		t.Errorf("ETFs = %+v, want none", got.ETFs)
	}
}

func TestPerformanceETFWithNoPrice(t *testing.T) {
	_, err := CalcPerformance(
		[]Category{{ID: 1, TargetBP: 10000}},
		[]ETF{{ID: 1, CategoryID: 1, IsDefault: true}, {ID: 2, CategoryID: 1}, {ID: 3, CategoryID: 1}},
		[]Purchase{buy(t, 1, 1, "10", "0"), buy(t, 2, 1, "10", "0"), buy(t, 3, 1, "10", "0")},
		map[int64]Price{1: closeAt(t, "10")},
	)
	var pe *PerformanceError
	if !errors.As(err, &pe) || !reflect.DeepEqual(pe.ETFIDs, []int64{2, 3}) {
		t.Errorf("error = %v, want a *PerformanceError for ETFs 2 and 3", err)
	}
}

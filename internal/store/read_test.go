package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

func date(t *testing.T, s string) value.Date {
	t.Helper()
	d, err := value.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func money(t *testing.T, s string) value.Money {
	t.Helper()
	m, err := value.ParseMoney(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// mustExec runs SQL for test setup and stops the test on an error.
func mustExec(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if err := exec(t, s, query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// seedTwoETFs adds category 1 with ETF 1 (AGGH, default) from seed, and
// ETF 2 (VWCE) in a second category.
func seedTwoETFs(t *testing.T, s *Store) {
	t.Helper()
	seed(t, s)
	mustExec(t, s, "INSERT INTO categories (id, name, target_bp) VALUES (2, 'Whole market', 7500)")
	mustExec(t, s, "INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (2, 'VWCE', 'FTSE All-World', 'XETRA', 2, 0)")
}

func TestListETFs(t *testing.T) {
	s := openTemp(t)
	if got, err := s.ListETFs(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("empty store: ListETFs = %v, %v; want no ETFs", got, err)
	}

	seedTwoETFs(t, s)
	// Inserted after VWCE, but sorts before it.
	mustExec(t, s, "INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (3, 'IUSN', 'World Small Cap', 'XETRA', 2, 1)")

	got, err := s.ListETFs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.ETF{
		{ID: 1, Ticker: "AGGH", Name: "Global Agg", Exchange: "XETRA", CategoryID: 1, IsDefault: true},
		{ID: 3, Ticker: "IUSN", Name: "World Small Cap", Exchange: "XETRA", CategoryID: 2, IsDefault: true},
		{ID: 2, Ticker: "VWCE", Name: "FTSE All-World", Exchange: "XETRA", CategoryID: 2, IsDefault: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ListETFs =\n%+v\nwant\n%+v", got, want)
	}
}

func TestListPurchasesInDateOrder(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)

	q := "INSERT INTO purchases (id, etf_id, date, units, price, fee) VALUES (?, ?, ?, ?, ?, ?)"
	mustExec(t, s, q, 1, 2, "2026-07-15", 3, money(t, "110.00"), money(t, "1.00"))
	mustExec(t, s, q, 2, 1, "2026-03-02", 10, money(t, "98.4567"), money(t, "0"))
	mustExec(t, s, q, 3, 2, "2026-03-02", 5, money(t, "100.00"), money(t, "2.50"))

	got, err := s.ListPurchases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Purchase{
		{ID: 2, ETFID: 1, Date: date(t, "2026-03-02"), Units: 10, Price: 984567, Fee: 0},
		{ID: 3, ETFID: 2, Date: date(t, "2026-03-02"), Units: 5, Price: 1000000, Fee: 25000},
		{ID: 1, ETFID: 2, Date: date(t, "2026-07-15"), Units: 3, Price: 1100000, Fee: 10000},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ListPurchases =\n%+v\nwant\n%+v", got, want)
	}
}

func TestPriceRange(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)
	ctx := context.Background()

	if _, _, ok, err := s.PriceRange(ctx, 1); err != nil || ok {
		t.Fatalf("no prices: ok = %v, err = %v; want false, nil", ok, err)
	}

	q := "INSERT INTO prices (etf_id, date, close) VALUES (?, ?, ?)"
	mustExec(t, s, q, 1, "2026-03-03", 1000000)
	mustExec(t, s, q, 1, "2026-12-29", 1100000)
	mustExec(t, s, q, 1, "2026-03-02", 990000)
	mustExec(t, s, q, 2, "2025-01-01", 500000) // another ETF, must not count

	first, last, ok, err := s.PriceRange(ctx, 1)
	if err != nil || !ok {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
	if first != date(t, "2026-03-02") || last != date(t, "2026-12-29") {
		t.Errorf("PriceRange = %s to %s, want 2026-03-02 to 2026-12-29", first, last)
	}
}

func TestSavePricesSkipsStoredDates(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)
	ctx := context.Background()

	stored := domain.Price{Date: date(t, "2026-03-03"), Close: money(t, "100.00")}
	if n, err := s.SavePrices(ctx, 1, []domain.Price{stored}); err != nil || n != 1 {
		t.Fatalf("first save = %d, %v; want 1, nil", n, err)
	}

	n, err := s.SavePrices(ctx, 1, []domain.Price{
		{Date: date(t, "2026-03-02"), Close: money(t, "99.00")},
		{Date: date(t, "2026-03-03"), Close: money(t, "123.45")}, // already stored
		{Date: date(t, "2026-03-04"), Close: money(t, "101.00")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("SavePrices = %d, want 2", n)
	}

	var got value.Money
	if err := s.db.QueryRow("SELECT close FROM prices WHERE etf_id = 1 AND date = '2026-03-03'").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != stored.Close {
		t.Errorf("stored close changed to %s, want %s", got.Format(4), stored.Close.Format(4))
	}
}

func TestSavePricesEmpty(t *testing.T) {
	s := openTemp(t)
	if n, err := s.SavePrices(context.Background(), 1, nil); n != 0 || err != nil {
		t.Errorf("SavePrices(nil) = %d, %v; want 0, nil", n, err)
	}
}

func TestSavePricesIsOneTransaction(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)

	// The second price breaks the CHECK (close > 0), so the first must
	// not stay either.
	_, err := s.SavePrices(context.Background(), 1, []domain.Price{
		{Date: date(t, "2026-03-02"), Close: money(t, "99.00")},
		{Date: date(t, "2026-03-03"), Close: 0},
	})
	if err == nil {
		t.Fatal("SavePrices with a zero close returned no error")
	}
	if _, _, ok, _ := s.PriceRange(context.Background(), 1); ok {
		t.Error("a failed SavePrices left a price in the store")
	}
}

func TestLatestPrices(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)
	mustExec(t, s, "INSERT INTO etfs (id, ticker, name, exchange, category_id) VALUES (3, 'IUSN', 'World Small Cap', 'XETRA', 2)")

	q := "INSERT INTO prices (etf_id, date, close) VALUES (?, ?, ?)"
	mustExec(t, s, q, 1, "2026-12-28", 1000000)
	mustExec(t, s, q, 1, "2026-12-29", 1010000)
	mustExec(t, s, q, 2, "2026-12-23", 1300000)

	got, err := s.LatestPrices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]domain.Price{
		1: {Date: date(t, "2026-12-29"), Close: 1010000},
		2: {Date: date(t, "2026-12-23"), Close: 1300000},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LatestPrices = %+v, want %+v (no entry for ETF 3)", got, want)
	}
}

func TestReplacePrices(t *testing.T) {
	s := openTemp(t)
	seedTwoETFs(t, s)
	ctx := context.Background()
	q := "INSERT INTO prices (etf_id, date, close) VALUES (?, ?, ?)"
	mustExec(t, s, q, 1, "2026-03-02", 990000)
	mustExec(t, s, q, 1, "2026-12-29", 1000000)
	mustExec(t, s, q, 2, "2026-12-29", 500000) // another ETF, must stay

	err := s.ReplacePrices(ctx, 1, []domain.Price{
		{Date: date(t, "2026-12-22"), Close: 1700000},
		{Date: date(t, "2026-12-23"), Close: 1710000},
	})
	if err != nil {
		t.Fatal(err)
	}
	first, last, ok, _ := s.PriceRange(ctx, 1)
	if !ok || first != date(t, "2026-12-22") || last != date(t, "2026-12-23") {
		t.Errorf("ETF 1 prices %s to %s, want only the new ones", first, last)
	}
	if _, last, ok, _ := s.PriceRange(ctx, 2); !ok || last != date(t, "2026-12-29") {
		t.Error("ReplacePrices changed another ETF")
	}

	// A bad price rolls back the delete too.
	if err := s.ReplacePrices(ctx, 1, []domain.Price{{Date: date(t, "2026-12-24"), Close: 0}}); err == nil {
		t.Fatal("ReplacePrices with a zero close returned no error")
	}
	if first, _, _, _ := s.PriceRange(ctx, 1); first != date(t, "2026-12-22") {
		t.Error("a failed ReplacePrices removed the stored prices")
	}
}

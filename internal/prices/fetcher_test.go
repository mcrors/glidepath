package prices

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/store"
	"github.com/mcrors/glidepath/internal/value"
)

var berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return loc
}()

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeSource returns one price, dated to, for each call, and records the
// calls. It fails for the tickers in fail.
type fakeSource struct {
	mu    sync.Mutex
	fail  map[string]bool
	empty bool // return no prices
	calls []sourceCall
}

type sourceCall struct {
	ticker   string
	from, to value.Date
	at       time.Time
}

func (s *fakeSource) ClosingPrices(ctx context.Context, sym Symbol, from, to value.Date) ([]domain.Price, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, sourceCall{ticker: sym.Ticker, from: from, to: to, at: time.Now()})
	if s.fail[sym.Ticker] {
		return nil, errors.New("source down")
	}
	if s.empty {
		return nil, nil
	}
	return []domain.Price{{Date: to, Close: 1000000}}, nil
}

func (s *fakeSource) callsFor(ticker string) []sourceCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []sourceCall
	for _, c := range s.calls {
		if c.ticker == ticker {
			out = append(out, c)
		}
	}
	return out
}

func TestFetchFrom(t *testing.T) {
	today := date(t, "2026-12-29")
	tests := []struct {
		name                  string
		purchase              string // "" means no purchase
		firstPrice, lastPrice string // "" means no prices
		want                  string
	}{
		{"1: purchase before the earliest price is a backfill", "2026-03-02", "2026-11-30", "2026-12-23", "2026-03-02"},
		{"2: prices, purchase after the earliest price", "2026-12-01", "2026-11-30", "2026-12-23", "2026-12-24"},
		{"2: prices, no purchase", "", "2026-11-30", "2026-12-23", "2026-12-24"},
		{"3: purchase, no prices", "2026-03-02", "", "", "2026-03-02"},
		{"4: no purchase, no prices", "", "", "", "2026-11-29"},
		{"1: a Sunday purchase, the first price on the Monday after: no backfill", "2026-03-01", "2026-03-02", "2026-12-23", "2026-12-24"},
		{"1: a Sunday purchase, the first price a week later: backfill", "2026-03-01", "2026-03-09", "2026-12-23", "2026-03-01"},
		{"up to date: from is after today", "", "2026-11-30", "2026-12-29", "2026-12-30"},
	}
	for _, tt := range tests {
		var purchase, first, last value.Date
		if tt.purchase != "" {
			purchase = date(t, tt.purchase)
		}
		if tt.firstPrice != "" {
			first, last = date(t, tt.firstPrice), date(t, tt.lastPrice)
		}
		got := fetchFrom(today, purchase, tt.purchase != "", first, last, tt.firstPrice != "")
		if got.String() != tt.want {
			t.Errorf("%s: fetchFrom = %s, want %s", tt.name, got, tt.want)
		}
	}
}

// openSeeded opens a real store with three ETFs and returns it with a raw
// connection for more setup. ETF 1 (AGGH) has one price on 2026-12-01.
func openSeeded(t *testing.T) *store.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "glidepath.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Bonds', 10000)",
		"INSERT INTO etfs (id, ticker, name, exchange, category_id) VALUES (1, 'AGGH', 'Global Agg', 'XETRA', 1)",
		"INSERT INTO etfs (id, ticker, name, exchange, category_id) VALUES (2, 'VWCE', 'FTSE All-World', 'XETRA', 1)",
		"INSERT INTO etfs (id, ticker, name, exchange, category_id) VALUES (3, 'IUSN', 'World Small Cap', 'XETRA', 1)",
		"INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-12-01', 990000)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return st
}

func fixedNow(t *testing.T, s string) func() time.Time {
	t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04", s, berlin)
	if err != nil {
		t.Fatal(err)
	}
	return func() time.Time { return at }
}

func TestRunOneFailureDoesNotStopOthers(t *testing.T) {
	st := openSeeded(t)
	src := &fakeSource{fail: map[string]bool{"AGGH": true}}
	// After the fetch time, so the close of 2026-12-29 can exist.
	f := NewFetcher(Options{
		Store: st, Source: src, Location: berlin, Hour: 22,
		Logger: quietLogger(), Now: fixedNow(t, "2026-12-29 23:00"),
	})
	ctx := context.Background()

	failed := f.run(ctx, nil)

	if failed.all || len(failed.ids) != 1 || !failed.ids[1] {
		t.Errorf("failed = %+v, want ETF 1 only", failed)
	}
	for _, id := range []int64{2, 3} {
		if _, last, ok, err := st.PriceRange(ctx, id); err != nil || !ok || last != date(t, "2026-12-29") {
			t.Errorf("ETF %d: last price %s, ok %v, err %v; want 2026-12-29", id, last, ok, err)
		}
	}
	first, last, ok, err := st.PriceRange(ctx, 1)
	if err != nil || !ok || first != date(t, "2026-12-01") || last != date(t, "2026-12-01") {
		t.Errorf("failed ETF: prices %s to %s, ok %v, err %v; want only 2026-12-01", first, last, ok, err)
	}

	status := f.Status()
	if len(status.Failures) != 1 || status.Failures[0].Ticker != "AGGH" || !strings.Contains(status.Failures[0].Err, "source down") {
		t.Errorf("status failures = %+v", status.Failures)
	}
	if status.LastRun.IsZero() {
		t.Error("status has no last run time")
	}

	// AGGH: rule 2, from the day after its stored price. The others: rule 4.
	if c := src.callsFor("AGGH"); len(c) != 1 || c[0].from != date(t, "2026-12-02") {
		t.Errorf("AGGH calls = %+v, want one from 2026-12-02", c)
	}
	if c := src.callsFor("VWCE"); len(c) != 1 || c[0].from != date(t, "2026-11-29") || c[0].to != date(t, "2026-12-29") {
		t.Errorf("VWCE calls = %+v, want one from 2026-11-29 to 2026-12-29", c)
	}
}

func TestRunWithNoNewPrices(t *testing.T) {
	st := openSeeded(t)
	var logBuf bytes.Buffer
	f := NewFetcher(Options{
		Store: st, Source: &fakeSource{empty: true}, Location: berlin, Hour: 22,
		Logger: slog.New(slog.NewTextHandler(&logBuf, nil)), Now: fixedNow(t, "2026-12-29 12:00"),
	})

	if failed := f.run(context.Background(), nil); !failed.empty() {
		t.Errorf("failed = %+v, want none", failed)
	}
	if strings.Contains(logBuf.String(), "level=ERROR") {
		t.Errorf("log has an error:\n%s", logBuf.String())
	}
	if got := strings.Count(logBuf.String(), "saved=0"); got != 3 {
		t.Errorf("log has %d lines with saved=0, want 3:\n%s", got, logBuf.String())
	}
}

// memStore is an in-memory Store for the schedule tests. A real SQLite
// store starts goroutines that do not belong in a synctest bubble.
type memStore struct {
	mu     sync.Mutex
	etfs   []domain.ETF
	prices map[int64][]value.Date
	runs   []time.Time // the time of each ListETFs call, one per run
}

func newMemStore(tickers ...string) *memStore {
	s := &memStore{prices: make(map[int64][]value.Date)}
	for i, tk := range tickers {
		s.etfs = append(s.etfs, domain.ETF{ID: int64(i + 1), Ticker: tk, Exchange: "XETRA"})
	}
	return s
}

func (s *memStore) ListETFs(context.Context) ([]domain.ETF, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append(s.runs, time.Now())
	return s.etfs, nil
}

func (s *memStore) ListPurchases(context.Context) ([]domain.Purchase, error) { return nil, nil }

func (s *memStore) PriceRange(_ context.Context, id int64) (first, last value.Date, ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.prices[id]
	if len(d) == 0 {
		return first, last, false, nil
	}
	return d[0], d[len(d)-1], true, nil
}

func (s *memStore) SavePrices(_ context.Context, id int64, prices []domain.Price) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range prices {
		s.prices[id] = append(s.prices[id], p.Date)
	}
	return len(prices), nil
}

func (s *memStore) runTimes() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Time(nil), s.runs...)
}

// startFetcher runs a fetcher in the bubble and returns a function that
// stops it and waits for Run to return.
func startFetcher(st Store, src Source) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	f := NewFetcher(Options{Store: st, Source: src, Location: berlin, Hour: 22, Logger: quietLogger()})
	done := make(chan struct{})
	go func() {
		f.Run(ctx)
		close(done)
	}()
	return func() {
		cancel()
		<-done
	}
}

func TestRunSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The bubble starts at 2000-01-01 00:00 UTC, 01:00 in Berlin.
		// Berlin moved to summer time on 2000-03-26.
		st := newMemStore("VWCE")
		stop := startFetcher(st, &fakeSource{})
		time.Sleep(time.Until(time.Date(2000, 3, 28, 12, 0, 0, 0, berlin)))
		stop()

		runs := st.runTimes()
		if got := runs[0].In(berlin).Format("2006-01-02 15:04"); got != "2000-01-01 01:00" {
			t.Errorf("first run at %s, want 2000-01-01 01:00, the startup run", got)
		}
		daily := runs[1:]
		// One run each day from 2000-01-01 to 2000-03-27, both included.
		if len(daily) != 87 {
			t.Errorf("%d daily runs, want 87", len(daily))
		}
		for i, r := range daily {
			local := r.In(berlin)
			if local.Hour() != 22 || local.Minute() != 0 {
				t.Errorf("daily run %d at %s, want 22:00 Berlin", i, local)
			}
			if i > 0 && value.DateOf(local) != value.DateOf(daily[i-1].In(berlin)).AddDays(1) {
				t.Errorf("daily run %d on %s, not the day after the previous run", i, local)
			}
		}
		// 22:00 in Berlin is 21:00 UTC in winter and 20:00 UTC in summer.
		for _, r := range daily {
			switch value.DateOf(r.In(berlin)).String() {
			case "2000-03-25":
				if r.UTC().Hour() != 21 {
					t.Errorf("run on 2000-03-25 at %s UTC, want 21:00", r.UTC())
				}
			case "2000-03-26":
				if r.UTC().Hour() != 20 {
					t.Errorf("run on 2000-03-26 at %s UTC, want 20:00", r.UTC())
				}
			}
		}
	})
}

func TestRunRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore("AGGH", "VWCE")
		src := &fakeSource{fail: map[string]bool{"AGGH": true}}
		stop := startFetcher(st, src)
		// Stop before 23:00, the first retry after the failed daily run.
		time.Sleep(time.Until(time.Date(2000, 1, 1, 22, 30, 0, 0, berlin)))
		stop()

		var got []string
		for _, c := range src.callsFor("AGGH") {
			got = append(got, c.at.In(berlin).Format("15:04"))
		}
		// Startup, 3 retries 1 hour apart, no fourth retry, then the
		// daily run.
		want := "01:00 02:00 03:00 04:00 22:00"
		if strings.Join(got, " ") != want {
			t.Errorf("AGGH calls at %v, want %s", got, want)
		}

		// VWCE succeeds at startup. The retries skip it, and at 22:00 its
		// prices are up to date, so it gets no second call.
		if c := src.callsFor("VWCE"); len(c) != 1 {
			t.Errorf("VWCE has %d calls, want 1", len(c))
		}
	})
}

func TestRunStopsOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newMemStore("VWCE")
		stop := startFetcher(st, &fakeSource{})
		synctest.Wait() // the startup run is done, Run waits on its timer
		start := time.Now()
		stop() // returns only after Run returns
		if time.Since(start) != 0 {
			t.Errorf("Run took %s of fake time to stop, want 0", time.Since(start))
		}
	})
}

func TestNextDaily(t *testing.T) {
	tests := []struct{ now, want string }{
		{"2026-12-29 12:00", "2026-12-29 22:00"},
		{"2026-12-29 22:00", "2026-12-30 22:00"}, // exactly at the time: next day
		{"2026-12-29 23:00", "2026-12-30 22:00"},
		{"2026-12-31 23:00", "2027-01-01 22:00"},
	}
	for _, tt := range tests {
		got := nextDaily(fixedNow(t, tt.now)(), berlin, 22, 0)
		if s := got.In(berlin).Format("2006-01-02 15:04"); s != tt.want {
			t.Errorf("nextDaily(%s) = %s, want %s", tt.now, s, tt.want)
		}
	}
}

func TestExpectedClose(t *testing.T) {
	tests := []struct{ now, want string }{
		{"2026-12-30 12:00", "2026-12-29"}, // Wednesday, before 22:00
		{"2026-12-30 21:59", "2026-12-29"},
		{"2026-12-30 22:00", "2026-12-30"}, // from the fetch time on
		{"2026-12-30 23:30", "2026-12-30"},
		{"2027-01-02 12:00", "2027-01-01"}, // Saturday before 22:00: Friday
		{"2027-01-02 23:00", "2027-01-01"}, // Saturday after 22:00: Friday
		{"2027-01-03 23:00", "2027-01-01"}, // Sunday: Friday
		{"2027-01-04 09:00", "2027-01-01"}, // Monday before 22:00: Friday
		{"2027-01-04 22:30", "2027-01-04"}, // Monday after 22:00
		{"2027-03-28 23:00", "2027-03-26"}, // Sunday of the summer time change
		{"2027-03-29 22:00", "2027-03-29"}, // Monday after the change
	}
	for _, tt := range tests {
		got := expectedClose(fixedNow(t, tt.now)(), berlin, 22, 0)
		if got.String() != tt.want {
			t.Errorf("expectedClose(%s) = %s, want %s", tt.now, got, tt.want)
		}
	}
}

func TestRunMakesNoCallWhenUpToDate(t *testing.T) {
	st := openSeeded(t) // AGGH has a price on 2026-12-01
	ctx := context.Background()
	for _, id := range []int64{1, 2, 3} {
		d := date(t, "2026-12-29")
		if _, err := st.SavePrices(ctx, id, []domain.Price{{Date: d, Close: 1000000}}); err != nil {
			t.Fatal(err)
		}
	}
	src := &fakeSource{}
	// Wednesday noon: the expected close is Tuesday 2026-12-29, which all
	// ETFs have. This is a restart of make dev during the day.
	f := NewFetcher(Options{
		Store: st, Source: src, Location: berlin, Hour: 22,
		Logger: quietLogger(), Now: fixedNow(t, "2026-12-30 12:00"),
	})
	if failed := f.run(ctx, nil); !failed.empty() {
		t.Errorf("failed = %+v", failed)
	}
	if len(src.calls) != 0 {
		t.Errorf("%d calls, want 0: %+v", len(src.calls), src.calls)
	}

	// At 22:00 the close of 2026-12-30 can exist, so each ETF gets a call.
	f.opts.Now = fixedNow(t, "2026-12-30 22:00")
	f.run(ctx, nil)
	if len(src.calls) != 3 {
		t.Errorf("%d calls after 22:00, want 3", len(src.calls))
	}
}

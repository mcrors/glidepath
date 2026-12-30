package prices

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

// Store is what the fetcher reads and writes. *store.Store implements it.
type Store interface {
	ListETFs(ctx context.Context) ([]domain.ETF, error)
	ListPurchases(ctx context.Context) ([]domain.Purchase, error)
	PriceRange(ctx context.Context, etfID int64) (first, last value.Date, ok bool, err error)
	SavePrices(ctx context.Context, etfID int64, prices []domain.Price) (int, error)
}

const (
	retryDelay = time.Hour
	maxRetries = 3
	// newETFDays is how far back the fetcher goes for an ETF with no
	// prices and no purchases, so a new default ETF has a price for the
	// spread before the first buy.
	newETFDays = 30
)

// Options holds what the fetcher needs.
type Options struct {
	Store    Store
	Source   Source
	Location *time.Location // the time zone of "today" and of the fetch time
	Hour     int            // the daily fetch time
	Minute   int
	Logger   *slog.Logger
	Now      func() time.Time // time.Now if nil
}

// Failure is one ETF that failed in the last run.
type Failure struct {
	Ticker string
	Err    string
}

// Status is the result of the last run.
type Status struct {
	LastRun  time.Time // zero before the first run
	Failures []Failure
}

// Fetcher gets new closing prices for all ETFs at startup and once a day.
type Fetcher struct {
	opts Options

	mu     sync.Mutex
	status Status
}

// NewFetcher returns a fetcher. Call Run to start it.
func NewFetcher(opts Options) *Fetcher {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Fetcher{opts: opts}
}

// Status returns the result of the last run. It is safe to call from
// other goroutines.
func (f *Fetcher) Status() Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.status
	s.Failures = append([]Failure(nil), s.Failures...)
	return s
}

// Run fetches at once, then each day at the fetch time, until ctx is
// cancelled. After a run with failures, it retries the failed ETFs 1 hour
// later, a maximum of 3 times before the next daily run.
func (f *Fetcher) Run(ctx context.Context) {
	failed := f.run(ctx, nil)
	retries := 0

	for {
		now := f.opts.Now()
		next := nextDaily(now, f.opts.Location, f.opts.Hour, f.opts.Minute)
		retry := !failed.empty() && retries < maxRetries && now.Add(retryDelay).Before(next)
		if retry {
			next = now.Add(retryDelay)
		}

		timer := time.NewTimer(next.Sub(now))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		if retry {
			retries++
			failed = f.run(ctx, &failed)
		} else {
			retries = 0
			failed = f.run(ctx, nil)
		}
	}
}

// nextDaily returns the next time after now at hour:minute in loc.
// time.Date handles a daylight saving change.
func nextDaily(now time.Time, loc *time.Location, hour, minute int) time.Time {
	t := now.In(loc)
	next := time.Date(t.Year(), t.Month(), t.Day(), hour, minute, 0, 0, loc)
	if !next.After(t) {
		next = time.Date(t.Year(), t.Month(), t.Day()+1, hour, minute, 0, 0, loc)
	}
	return next
}

// pending is a set of ETFs to fetch again. all means every ETF, after a
// run that could not list the ETFs.
type pending struct {
	all bool
	ids map[int64]bool
}

func (p pending) empty() bool       { return !p.all && len(p.ids) == 0 }
func (p pending) has(id int64) bool { return p.all || p.ids[id] }

// run fetches the ETFs in only, or all ETFs if only is nil. It returns
// the ETFs that failed.
func (f *Fetcher) run(ctx context.Context, only *pending) pending {
	start := f.opts.Now()
	today := value.DateOf(start.In(f.opts.Location))
	to := expectedClose(start, f.opts.Location, f.opts.Hour, f.opts.Minute)

	etfs, purchases, err := f.load(ctx)
	if err != nil {
		if ctx.Err() == nil {
			f.opts.Logger.Error("fetch run failed", "error", err)
			f.setStatus(start, []Failure{{Err: err.Error()}})
		}
		return pending{all: true}
	}

	firstPurchase := make(map[int64]value.Date)
	for _, p := range purchases { // sorted by date, so the first one wins
		if _, ok := firstPurchase[p.ETFID]; !ok {
			firstPurchase[p.ETFID] = p.Date
		}
	}

	failed := pending{ids: make(map[int64]bool)}
	var failures []Failure
	fetched := 0
	for _, e := range etfs {
		if only != nil && !only.has(e.ID) {
			continue
		}
		if err := f.fetchETF(ctx, e, firstPurchase, today, to); err != nil {
			if ctx.Err() != nil {
				return failed // shutdown, not a failure of the ETF
			}
			failed.ids[e.ID] = true
			failures = append(failures, Failure{Ticker: e.Ticker, Err: err.Error()})
		}
		fetched++
	}
	f.setStatus(start, failures)
	f.opts.Logger.Info("fetch run done", "retry", only != nil, "etfs", fetched, "failed", len(failures))
	return failed
}

func (f *Fetcher) load(ctx context.Context) ([]domain.ETF, []domain.Purchase, error) {
	etfs, err := f.opts.Store.ListETFs(ctx)
	if err != nil {
		return nil, nil, err
	}
	purchases, err := f.opts.Store.ListPurchases(ctx)
	if err != nil {
		return nil, nil, err
	}
	return etfs, purchases, nil
}

// fetchETF gets and stores the new prices of one ETF up to to, the
// expected close date, and logs one line.
func (f *Fetcher) fetchETF(ctx context.Context, e domain.ETF, firstPurchase map[int64]value.Date, today, to value.Date) error {
	log := f.opts.Logger.With("ticker", e.Ticker)

	first, last, hasPrices, err := f.opts.Store.PriceRange(ctx, e.ID)
	if err != nil {
		log.Error("fetch failed", "error", err)
		return err
	}
	purchase, hasPurchase := firstPurchase[e.ID]
	from := fetchFrom(today, purchase, hasPurchase, first, last, hasPrices)
	if from.After(to) {
		log.Info("fetch skipped, prices up to date", "from", from.String(), "to", to.String())
		return nil
	}

	prices, err := f.opts.Source.ClosingPrices(ctx, Symbol{Ticker: e.Ticker, Exchange: e.Exchange}, from, to)
	if err == nil {
		var saved int
		saved, err = f.opts.Store.SavePrices(ctx, e.ID, prices)
		if err == nil {
			log.Info("fetched", "from", from.String(), "to", to.String(), "saved", saved)
			return nil
		}
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	log.Error("fetch failed", "from", from.String(), "to", to.String(), "error", err)
	return err
}

// expectedClose returns the latest date whose close can exist at now:
// yesterday before the fetch time, today from the fetch time on, moved
// back to Friday from a Saturday or a Sunday. Xetra publishes a close only
// in the evening, so a call for a later date returns no rows.
func expectedClose(now time.Time, loc *time.Location, hour, minute int) value.Date {
	t := now.In(loc)
	d := value.DateOf(t)
	if t.Hour()*60+t.Minute() < hour*60+minute {
		d = d.AddDays(-1)
	}
	return lastWeekday(d)
}

// lastWeekday moves a Saturday or a Sunday back to the Friday before.
func lastWeekday(d value.Date) value.Date {
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDays(-1)
	}
	return d
}

// nextWeekday moves a Saturday or a Sunday forward to the Monday after.
func nextWeekday(d value.Date) value.Date {
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDays(1)
	}
	return d
}

// fetchFrom returns the first date to fetch for one ETF, with the rules
// of the LLD in this order:
//
//  1. A purchase before the earliest stored price: from the first
//     purchase. This is the backfill. The check uses the first weekday on
//     or after the purchase, because a weekend date has no price.
//  2. Stored prices: from the day after the latest one.
//  3. Purchases but no prices: from the first purchase.
//  4. No prices and no purchases: from today minus 30 days.
func fetchFrom(today, firstPurchase value.Date, hasPurchase bool, firstPrice, lastPrice value.Date, hasPrices bool) value.Date {
	switch {
	case hasPurchase && hasPrices && nextWeekday(firstPurchase).Before(firstPrice):
		return firstPurchase
	case hasPrices:
		return lastPrice.AddDays(1)
	case hasPurchase:
		return firstPurchase
	default:
		return today.AddDays(-newETFDays)
	}
}

func (f *Fetcher) setStatus(start time.Time, failures []Failure) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = Status{LastRun: start, Failures: failures}
}

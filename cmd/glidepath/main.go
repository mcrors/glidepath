// Command glidepath serves the Glidepath web app.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata" // distroless and scratch images have no time zone files

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/prices"
	"github.com/mcrors/glidepath/internal/store"
	"github.com/mcrors/glidepath/internal/value"
	"github.com/mcrors/glidepath/internal/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "glidepath:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return fmt.Errorf("config:\n%w", err)
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)
	log.Info("starting",
		"version", version,
		"addr", cfg.Addr,
		"db_path", cfg.DBPath,
		"tz", cfg.Location.String(),
		"fetch_time", cfg.FetchTime.String(),
		"log_level", cfg.LogLevel.String(),
		"eodhd_key_set", cfg.EODHDKey != "",
	)
	if cfg.EODHDKey == "" {
		log.Warn("price fetch is off: no EODHD API key")
	}

	// SQLite creates the database file, but not its folder.
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o750); err != nil {
		return fmt.Errorf("create database folder: %w", err)
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Error("close database", "error", err)
		}
	}()

	// fetchStatus, priceCheck and refetch stay nil when price fetch is off.
	var fetchStatus func() web.FetchStatus
	var priceCheck web.PriceCheck
	var refetch web.PriceRefetch
	if cfg.EODHDKey != "" {
		source := prices.NewEODHD(cfg.EODHDKey)
		fetcher, stopFetcher := startFetcher(cfg, st, source, log)
		// Deferred after st.Close, so it runs first: the fetcher stops
		// before the database closes.
		defer stopFetcher()
		fetchStatus = func() web.FetchStatus { return toWebStatus(fetcher.Status()) }
		priceCheck = newPriceCheck(source, cfg.Location)
		refetch = newPriceRefetch(source, cfg)
	}

	handler, err := web.New(web.Options{
		Store:        st,
		Logger:       log,
		Version:      version,
		Location:     cfg.Location,
		FetchStatus:  fetchStatus,
		PriceCheck:   priceCheck,
		PriceRefetch: refetch,
	})
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}

// startFetcher runs the price fetcher in a goroutine. The returned
// function cancels it and waits until it returns.
func startFetcher(cfg config, st *store.Store, source prices.Source, log *slog.Logger) (*prices.Fetcher, func()) {
	fetcher := prices.NewFetcher(prices.Options{
		Store:    st,
		Source:   source,
		Location: cfg.Location,
		Hour:     cfg.FetchTime.Hour,
		Minute:   cfg.FetchTime.Minute,
		Logger:   log.With("component", "fetcher"),
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		fetcher.Run(ctx)
	}()

	return fetcher, func() {
		cancel()
		<-done
		log.Info("fetcher stopped")
	}
}

// toWebStatus converts the fetcher status to the type of the web package.
// web does not import prices.
func toWebStatus(s prices.Status) web.FetchStatus {
	out := web.FetchStatus{LastRun: s.LastRun}
	for _, f := range s.Failures {
		out.Failures = append(out.Failures, web.FetchFailure{Ticker: f.Ticker, Err: f.Err})
	}
	return out
}

// priceCheckDays is how far back the symbol check looks. 14 days always
// hold some trading days, also around the Christmas holidays.
const priceCheckDays = 14

// newPriceCheck returns the symbol check for the web layer: the prices of
// the last 14 days, up to today in loc. It uses 1 EODHD call.
func newPriceCheck(source prices.Source, loc *time.Location) web.PriceCheck {
	return func(ctx context.Context, ticker, exchange string) ([]domain.Price, error) {
		to := value.DateOf(time.Now().In(loc))
		return source.ClosingPrices(ctx, prices.Symbol{Ticker: ticker, Exchange: exchange}, to.AddDays(-priceCheckDays), to)
	}
}

// newPriceRefetch returns the refetch for the web layer: the prices from
// from up to the expected close date of the fetcher. It uses 1 EODHD call.
func newPriceRefetch(source prices.Source, cfg config) web.PriceRefetch {
	return func(ctx context.Context, ticker, exchange string, from value.Date) ([]domain.Price, error) {
		to := prices.ExpectedClose(time.Now(), cfg.Location, cfg.FetchTime.Hour, cfg.FetchTime.Minute)
		return source.ClosingPrices(ctx, prices.Symbol{Ticker: ticker, Exchange: exchange}, from, to)
	}
}

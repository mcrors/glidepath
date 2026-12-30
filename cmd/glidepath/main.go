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

	"github.com/mcrors/glidepath/internal/prices"
	"github.com/mcrors/glidepath/internal/store"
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

	if cfg.EODHDKey != "" {
		stopFetcher := startFetcher(cfg, st, log)
		// Deferred after st.Close, so it runs first: the fetcher stops
		// before the database closes.
		defer stopFetcher()
	}

	handler, err := web.New(web.Options{DB: st, Logger: log, Version: version})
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
func startFetcher(cfg config, st *store.Store, log *slog.Logger) (stop func()) {
	fetcher := prices.NewFetcher(prices.Options{
		Store:    st,
		Source:   prices.NewEODHD(cfg.EODHDKey),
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

	return func() {
		cancel()
		<-done
		log.Info("fetcher stopped")
	}
}

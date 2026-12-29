package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"
)

// config holds the settings from the GLIDEPATH_* environment variables.
type config struct {
	Addr      string
	DBPath    string
	EODHDKey  string
	Location  *time.Location
	FetchTime clock
	LogLevel  slog.Level
}

// clock is a time of day, such as 22:00.
type clock struct {
	Hour, Minute int
}

func (c clock) String() string {
	return fmt.Sprintf("%02d:%02d", c.Hour, c.Minute)
}

// loadConfig reads the settings with getenv, which is os.Getenv outside
// tests. It returns all problems together, so one start shows them all.
func loadConfig(getenv func(string) string) (config, error) {
	get := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}

	cfg := config{
		Addr:     get("GLIDEPATH_ADDR", ":8080"),
		DBPath:   get("GLIDEPATH_DB_PATH", "/data/glidepath.db"),
		EODHDKey: getenv("GLIDEPATH_EODHD_API_KEY"),
	}
	var errs []error

	if _, _, err := net.SplitHostPort(cfg.Addr); err != nil {
		errs = append(errs, fmt.Errorf("GLIDEPATH_ADDR %q: %w", cfg.Addr, err))
	}

	tz := get("GLIDEPATH_TZ", "Europe/Berlin")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		errs = append(errs, fmt.Errorf("GLIDEPATH_TZ %q: %w", tz, err))
	}
	cfg.Location = loc

	fetch := get("GLIDEPATH_FETCH_TIME", "22:00")
	t, err := time.Parse("15:04", fetch)
	if err != nil {
		errs = append(errs, fmt.Errorf("GLIDEPATH_FETCH_TIME %q: use HH:MM, 00:00 to 23:59", fetch))
	}
	cfg.FetchTime = clock{Hour: t.Hour(), Minute: t.Minute()}

	level := get("GLIDEPATH_LOG_LEVEL", "info")
	if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
		errs = append(errs, fmt.Errorf("GLIDEPATH_LOG_LEVEL %q: use debug, info, warn or error", level))
	}

	return cfg, errors.Join(errs...)
}

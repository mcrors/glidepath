package main

import (
	"log/slog"
	"strings"
	"testing"
)

// env returns a getenv function that reads from m.
func env(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(env(nil))
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q", cfg.Addr)
	}
	if cfg.DBPath != "/data/glidepath.db" {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
	if cfg.EODHDKey != "" {
		t.Errorf("EODHDKey = %q, want empty", cfg.EODHDKey)
	}
	if cfg.Location.String() != "Europe/Berlin" {
		t.Errorf("Location = %s", cfg.Location)
	}
	if cfg.FetchTime != (clock{22, 0}) {
		t.Errorf("FetchTime = %s", cfg.FetchTime)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %s", cfg.LogLevel)
	}
}

func TestLoadConfigValues(t *testing.T) {
	cfg, err := loadConfig(env(map[string]string{
		"GLIDEPATH_ADDR":          "127.0.0.1:9000",
		"GLIDEPATH_DB_PATH":       "tmp/g.db",
		"GLIDEPATH_EODHD_API_KEY": "secret",
		"GLIDEPATH_TZ":            "UTC",
		"GLIDEPATH_FETCH_TIME":    "06:30",
		"GLIDEPATH_LOG_LEVEL":     "debug",
	}))
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Addr != "127.0.0.1:9000" || cfg.DBPath != "tmp/g.db" || cfg.EODHDKey != "secret" {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.Location.String() != "UTC" {
		t.Errorf("Location = %s", cfg.Location)
	}
	if cfg.FetchTime != (clock{6, 30}) {
		t.Errorf("FetchTime = %s", cfg.FetchTime)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %s", cfg.LogLevel)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	tests := []struct {
		key, value string
	}{
		{"GLIDEPATH_ADDR", "8080"},
		{"GLIDEPATH_TZ", "Mars/Olympus"},
		{"GLIDEPATH_FETCH_TIME", "25:00"},
		{"GLIDEPATH_FETCH_TIME", "22:60"},
		{"GLIDEPATH_FETCH_TIME", "10pm"},
		{"GLIDEPATH_LOG_LEVEL", "loud"},
	}
	for _, tt := range tests {
		_, err := loadConfig(env(map[string]string{tt.key: tt.value}))
		if err == nil {
			t.Errorf("%s=%s: no error", tt.key, tt.value)
			continue
		}
		if !strings.Contains(err.Error(), tt.key) {
			t.Errorf("%s=%s: error %q does not name the variable", tt.key, tt.value, err)
		}
	}
}

func TestLoadConfigReportsAllErrors(t *testing.T) {
	_, err := loadConfig(env(map[string]string{
		"GLIDEPATH_FETCH_TIME": "25:00",
		"GLIDEPATH_LOG_LEVEL":  "loud",
	}))
	if err == nil {
		t.Fatal("no error")
	}
	for _, key := range []string{"GLIDEPATH_FETCH_TIME", "GLIDEPATH_LOG_LEVEL"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q does not name %s", err, key)
		}
	}
}

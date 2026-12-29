package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

// openTemp opens a store on a new file in a temp folder.
func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "glidepath.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	return v
}

func tableNames(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func TestOpenCreatesSchema(t *testing.T) {
	s := openTemp(t)

	want := []string{"categories", "etfs", "prices", "purchases"}
	if got := tableNames(t, s.db); !slices.Equal(got, want) {
		t.Errorf("tables = %v, want %v", got, want)
	}
	if got := userVersion(t, s.db); got != 1 {
		t.Errorf("user_version = %d, want 1", got)
	}
}

func TestOpenTwiceAppliesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "glidepath.db")
	first, err := Open(path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	first.Close()

	// If the runner applied 001_init.sql again, CREATE TABLE would fail.
	second, err := Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer second.Close()
	if got := userVersion(t, second.db); got != 1 {
		t.Errorf("user_version = %d, want 1", got)
	}
}

func TestFailedMigrationLeavesNoChange(t *testing.T) {
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "m.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	migrations := fstest.MapFS{
		"001_first.sql":  {Data: []byte("CREATE TABLE a (x INTEGER);")},
		"002_broken.sql": {Data: []byte("CREATE TABLE b (x INTEGER); THIS IS NOT SQL;")},
	}
	if err := migrate(context.Background(), db, migrations); err == nil {
		t.Fatal("migrate with a broken file returned no error")
	}

	if got := userVersion(t, db); got != 1 {
		t.Errorf("user_version = %d, want 1", got)
	}
	if got, want := tableNames(t, db), []string{"a"}; !slices.Equal(got, want) {
		t.Errorf("tables = %v, want %v: the broken file left a change", got, want)
	}
}

func TestLoadMigrationsOrder(t *testing.T) {
	migrations, err := loadMigrations(fstest.MapFS{
		"010_c.sql": {Data: []byte("c")},
		"002_b.sql": {Data: []byte("b")},
		"001_a.sql": {Data: []byte("a")},
		"README.md": {Data: []byte("not a migration")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, m := range migrations {
		got = append(got, m.version)
	}
	if want := []int{1, 2, 10}; !slices.Equal(got, want) {
		t.Errorf("versions = %v, want %v", got, want)
	}
}

func TestLoadMigrationsErrors(t *testing.T) {
	tests := map[string]fstest.MapFS{
		"no number":     {"init.sql": {}},
		"no underscore": {"001.sql": {}},
		"number zero":   {"000_init.sql": {}},
		"same number":   {"001_a.sql": {}, "1_b.sql": {}},
		"not a number":  {"one_init.sql": {}},
	}
	for name, fsys := range tests {
		if _, err := loadMigrations(fsys); err == nil {
			t.Errorf("%s: loadMigrations returned no error", name)
		}
	}
}

func TestPragmasOnNewConnection(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()

	// Hold one connection, so the pool must open a second one.
	first, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	var foreignKeys, busyTimeout int
	var journalMode string
	if err := second.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if err := second.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	if err := second.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
		t.Fatal(err)
	}

	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}
	if journalMode != "wal" {
		t.Errorf("journal_mode = %q, want \"wal\"", journalMode)
	}
	if busyTimeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", busyTimeout)
	}
}

func TestPing(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "glidepath.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Ping(context.Background()); err != nil {
		t.Errorf("Ping on an open store: %v", err)
	}
	s.Close()
	if err := s.Ping(context.Background()); err == nil {
		t.Error("Ping on a closed store returned no error")
	}
}

// exec runs one statement and converts its error with mapError.
func exec(t *testing.T, s *Store, query string, args ...any) error {
	t.Helper()
	_, err := s.db.Exec(query, args...)
	return mapError(err)
}

// seed adds one category with one default ETF, both with ID 1.
func seed(t *testing.T, s *Store) {
	t.Helper()
	for _, q := range []string{
		"INSERT INTO categories (id, name, target_bp) VALUES (1, 'Bonds', 2500)",
		"INSERT INTO etfs (id, ticker, name, exchange, category_id, is_default) VALUES (1, 'AGGH', 'Global Agg', 'XETRA', 1, 1)",
	} {
		if err := exec(t, s, q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

func TestSecondDefaultETFIsDuplicate(t *testing.T) {
	s := openTemp(t)
	seed(t, s)

	err := exec(t, s, "INSERT INTO etfs (ticker, name, exchange, category_id, is_default) VALUES ('VAGF', 'Global Bond', 'XETRA', 1, 1)")
	if !errors.Is(err, ErrDuplicate) {
		t.Errorf("second default ETF: error = %v, want ErrDuplicate", err)
	}

	// A second ETF that is not the default is allowed.
	if err := exec(t, s, "INSERT INTO etfs (ticker, name, exchange, category_id, is_default) VALUES ('VAGF', 'Global Bond', 'XETRA', 1, 0)"); err != nil {
		t.Errorf("second ETF that is not the default: %v", err)
	}
}

func TestDuplicateTickerAndExchange(t *testing.T) {
	s := openTemp(t)
	seed(t, s)

	err := exec(t, s, "INSERT INTO etfs (ticker, name, exchange, category_id) VALUES ('AGGH', 'Copy', 'XETRA', 1)")
	if !errors.Is(err, ErrDuplicate) {
		t.Errorf("error = %v, want ErrDuplicate", err)
	}
}

func TestDeleteCategoryWithETFIsInUse(t *testing.T) {
	s := openTemp(t)
	seed(t, s)

	if err := exec(t, s, "DELETE FROM categories WHERE id = 1"); !errors.Is(err, ErrInUse) {
		t.Errorf("error = %v, want ErrInUse", err)
	}
}

func TestPurchaseWithZeroUnitsFails(t *testing.T) {
	s := openTemp(t)
	seed(t, s)

	err := exec(t, s, "INSERT INTO purchases (etf_id, date, units, price, fee) VALUES (1, '2026-03-02', 0, 984567, 0)")
	if err == nil {
		t.Fatal("purchase with 0 units returned no error")
	}
	if errors.Is(err, ErrDuplicate) || errors.Is(err, ErrInUse) {
		t.Errorf("error = %v, want a plain CHECK error", err)
	}
}

func TestSecondPriceForSameDateIsDuplicate(t *testing.T) {
	s := openTemp(t)
	seed(t, s)

	q := "INSERT INTO prices (etf_id, date, close) VALUES (1, '2026-03-02', ?)"
	if err := exec(t, s, q, 984567); err != nil {
		t.Fatalf("first price: %v", err)
	}
	if err := exec(t, s, q, 990000); !errors.Is(err, ErrDuplicate) {
		t.Errorf("second price: error = %v, want ErrDuplicate", err)
	}
}

func TestMapError(t *testing.T) {
	if err := mapError(nil); err != nil {
		t.Errorf("mapError(nil) = %v", err)
	}
	if err := mapError(sql.ErrNoRows); !errors.Is(err, ErrNotFound) || !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("mapError(sql.ErrNoRows) = %v, want ErrNotFound that wraps sql.ErrNoRows", err)
	}
	other := errors.New("disk full")
	if err := mapError(other); err != other {
		t.Errorf("mapError(other) = %v, want the same error", err)
	}
}

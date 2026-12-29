// Package store reads and writes all Glidepath data in one SQLite file.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store is the SQLite store. It is safe for use by several goroutines.
type Store struct {
	db *sql.DB
}

// Open opens the SQLite file at path, creates it if it does not exist,
// and applies any migrations that the file does not have yet.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}

	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(context.Background(), db, migrations); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return &Store{db: db}, nil
}

// dsn returns the data source name for path. The _pragma parameters apply
// to each new connection in the pool, not only the first one.
//
// _txlock=immediate makes each transaction take the write lock at BEGIN.
// With the default deferred mode, a read that later becomes a write can
// fail with SQLITE_BUSY at once, without the busy_timeout wait.
func dsn(path string) string {
	return "file:" + path +
		"?_pragma=foreign_keys(1)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=busy_timeout(5000)" +
		"&_txlock=immediate"
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Ping checks that the database is open and answers.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

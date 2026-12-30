package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/mcrors/glidepath/internal/domain"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// The named errors of the store. They are the domain errors, so the web
// layer can check them without an import of store.
var (
	ErrNotFound  = domain.ErrNotFound
	ErrInUse     = domain.ErrInUse
	ErrDuplicate = domain.ErrDuplicate
)

// mapError converts a database error into ErrNotFound, ErrInUse or
// ErrDuplicate. The result wraps the original error, so the log keeps the
// SQLite message. Any other error stays as it is.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	}

	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return fmt.Errorf("%w: %w", ErrInUse, err)
		case sqlite3.SQLITE_CONSTRAINT_TRIGGER:
			// SQLite reports an ON DELETE RESTRICT failure with the
			// trigger code, not the foreign key code. The message tells
			// it apart from a failure in a real trigger.
			if strings.Contains(se.Error(), "FOREIGN KEY constraint failed") {
				return fmt.Errorf("%w: %w", ErrInUse, err)
			}
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return fmt.Errorf("%w: %w", ErrDuplicate, err)
		}
	}
	return err
}

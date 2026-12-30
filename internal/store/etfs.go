package store

import (
	"context"
	"fmt"

	"github.com/mcrors/glidepath/internal/domain"
)

// ListETFs returns all ETFs, sorted by ticker.
func (s *Store) ListETFs(ctx context.Context) ([]domain.ETF, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ticker, name, exchange, category_id, is_default
		FROM etfs
		ORDER BY ticker, exchange`)
	if err != nil {
		return nil, fmt.Errorf("list etfs: %w", err)
	}
	defer rows.Close()

	var etfs []domain.ETF
	for rows.Next() {
		var e domain.ETF
		if err := rows.Scan(&e.ID, &e.Ticker, &e.Name, &e.Exchange, &e.CategoryID, &e.IsDefault); err != nil {
			return nil, fmt.Errorf("list etfs: %w", err)
		}
		etfs = append(etfs, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list etfs: %w", err)
	}
	return etfs, nil
}

// GetETF returns one ETF. ErrNotFound if no row has the ID.
func (s *Store) GetETF(ctx context.Context, id int64) (domain.ETF, error) {
	var e domain.ETF
	err := s.db.QueryRowContext(ctx, `
		SELECT id, ticker, name, exchange, category_id, is_default
		FROM etfs WHERE id = ?`, id,
	).Scan(&e.ID, &e.Ticker, &e.Name, &e.Exchange, &e.CategoryID, &e.IsDefault)
	if err != nil {
		return e, fmt.Errorf("get etf %d: %w", id, mapError(err))
	}
	return e, nil
}

// CreateETF adds an ETF and returns its ID. If its category has no
// default ETF, the new ETF becomes the default. e.IsDefault is ignored.
// ErrDuplicate if the ticker and exchange exist.
func (s *Store) CreateETF(ctx context.Context, e domain.ETF) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("create etf %s: %w", e.Ticker, err)
	}
	defer tx.Rollback() // no effect after Commit

	var defaults int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM etfs WHERE category_id = ? AND is_default = 1`, e.CategoryID,
	).Scan(&defaults); err != nil {
		return 0, fmt.Errorf("create etf %s: %w", e.Ticker, err)
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO etfs (ticker, name, exchange, category_id, is_default)
		VALUES (?, ?, ?, ?, ?)`,
		e.Ticker, e.Name, e.Exchange, e.CategoryID, defaults == 0)
	if err != nil {
		return 0, fmt.Errorf("create etf %s: %w", e.Ticker, mapError(err))
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create etf %s: %w", e.Ticker, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("create etf %s: %w", e.Ticker, err)
	}
	return id, nil
}

// UpdateETF changes the ticker, name, exchange and category of an ETF.
// e.IsDefault is ignored. If the default ETF moves to another category,
// it stops being the default. ErrNotFound, ErrDuplicate.
func (s *Store) UpdateETF(ctx context.Context, e domain.ETF) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE etfs
		SET ticker = ?, name = ?, exchange = ?, category_id = ?,
		    is_default = CASE WHEN category_id = ? THEN is_default ELSE 0 END
		WHERE id = ?`,
		e.Ticker, e.Name, e.Exchange, e.CategoryID, e.CategoryID, e.ID)
	if err != nil {
		return fmt.Errorf("update etf %d: %w", e.ID, mapError(err))
	}
	return requireOneRow(res, "update etf", e.ID)
}

// SetDefaultETF makes an ETF the default of its category, in one
// transaction with the clear of the old default. ErrNotFound.
func (s *Store) SetDefaultETF(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set default etf %d: %w", id, err)
	}
	defer tx.Rollback() // no effect after Commit

	var categoryID int64
	if err := tx.QueryRowContext(ctx, `SELECT category_id FROM etfs WHERE id = ?`, id).Scan(&categoryID); err != nil {
		return fmt.Errorf("set default etf %d: %w", id, mapError(err))
	}
	// Clear first: the unique index allows one default in each category.
	if _, err := tx.ExecContext(ctx,
		`UPDATE etfs SET is_default = 0 WHERE category_id = ? AND is_default = 1`, categoryID,
	); err != nil {
		return fmt.Errorf("set default etf %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE etfs SET is_default = 1 WHERE id = ?`, id); err != nil {
		return fmt.Errorf("set default etf %d: %w", id, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("set default etf %d: %w", id, err)
	}
	return nil
}

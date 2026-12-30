package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

// PriceRange returns the dates of the earliest and the latest stored price
// of an ETF. ok is false when the ETF has no prices.
func (s *Store) PriceRange(ctx context.Context, etfID int64) (first, last value.Date, ok bool, err error) {
	var minDate, maxDate sql.NullString
	err = s.db.QueryRowContext(ctx,
		`SELECT MIN(date), MAX(date) FROM prices WHERE etf_id = ?`, etfID,
	).Scan(&minDate, &maxDate)
	if err != nil {
		return first, last, false, fmt.Errorf("price range of ETF %d: %w", etfID, err)
	}
	if !minDate.Valid {
		return first, last, false, nil
	}

	if first, err = value.ParseDate(minDate.String); err != nil {
		return first, last, false, fmt.Errorf("price range of ETF %d: %w", etfID, err)
	}
	if last, err = value.ParseDate(maxDate.String); err != nil {
		return first, last, false, fmt.Errorf("price range of ETF %d: %w", etfID, err)
	}
	return first, last, true, nil
}

// SavePrices stores the prices of an ETF in one transaction. A price for
// a date that is already stored is skipped, and the stored price stays
// unchanged. It returns the number of new rows.
func (s *Store) SavePrices(ctx context.Context, etfID int64, prices []domain.Price) (int, error) {
	if len(prices) == 0 {
		return 0, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("save prices of ETF %d: %w", etfID, err)
	}
	defer tx.Rollback() // no effect after Commit

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO prices (etf_id, date, close) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`)
	if err != nil {
		return 0, fmt.Errorf("save prices of ETF %d: %w", etfID, err)
	}
	defer stmt.Close()

	saved := 0
	for _, p := range prices {
		res, err := stmt.ExecContext(ctx, etfID, p.Date, p.Close)
		if err != nil {
			return 0, fmt.Errorf("save price of ETF %d on %s: %w", etfID, p.Date, mapError(err))
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("save prices of ETF %d: %w", etfID, err)
		}
		saved += int(n)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("save prices of ETF %d: %w", etfID, err)
	}
	return saved, nil
}

// LatestPrices returns the latest stored price of each ETF, by ETF ID.
// An ETF with no prices has no entry.
func (s *Store) LatestPrices(ctx context.Context) (map[int64]domain.Price, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.etf_id, p.date, p.close
		FROM prices p
		WHERE p.date = (SELECT MAX(date) FROM prices WHERE etf_id = p.etf_id)`)
	if err != nil {
		return nil, fmt.Errorf("latest prices: %w", err)
	}
	defer rows.Close()

	latest := make(map[int64]domain.Price)
	for rows.Next() {
		var etfID int64
		var p domain.Price
		if err := rows.Scan(&etfID, &p.Date, &p.Close); err != nil {
			return nil, fmt.Errorf("latest prices: %w", err)
		}
		latest[etfID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("latest prices: %w", err)
	}
	return latest, nil
}

// ReplacePrices removes all stored prices of an ETF and stores prices in
// their place, in one transaction. Use it after a change of the ticker or
// the exchange: the old prices belong to another listing.
func (s *Store) ReplacePrices(ctx context.Context, etfID int64, prices []domain.Price) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("replace prices of ETF %d: %w", etfID, err)
	}
	defer tx.Rollback() // no effect after Commit

	if _, err := tx.ExecContext(ctx, `DELETE FROM prices WHERE etf_id = ?`, etfID); err != nil {
		return fmt.Errorf("replace prices of ETF %d: %w", etfID, err)
	}
	for _, p := range prices {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO prices (etf_id, date, close) VALUES (?, ?, ?)`, etfID, p.Date, p.Close,
		); err != nil {
			return fmt.Errorf("replace price of ETF %d on %s: %w", etfID, p.Date, mapError(err))
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("replace prices of ETF %d: %w", etfID, err)
	}
	return nil
}

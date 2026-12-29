package sqlitedb

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Querier reads: a *sql.DB or a *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Each has scan read each row of a query.
func Each(ctx context.Context, db Querier, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// All are the rows of a query, each read by scan.
func All[T any](ctx context.Context, db Querier, scan func(*sql.Rows, *T) error, query string, args ...any) ([]T, error) {
	var out []T
	err := Each(ctx, db, func(rows *sql.Rows) error {
		var one T
		err := scan(rows, &one)
		out = append(out, one)
		return err
	}, query, args...)
	return out, err
}

// Column reads a row of one column, for All.
func Column[T any](rows *sql.Rows, one *T) error { return rows.Scan(one) }

// List is values as json_each reads them.
func List[T any](values []T) (string, error) {
	b, err := json.Marshal(values)
	return string(b), err
}

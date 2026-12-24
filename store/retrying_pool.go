// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxSerializationAttempts bounds how often one statement is sent again.
const maxSerializationAttempts = 10

// retryingPool runs a single statement again after a serialization failure
// (SQLSTATE 40001). The stores are written for READ COMMITTED, where a
// concurrent change makes a conditional statement match no row; when the
// database defaults to a stricter level the statement fails instead. It ran
// in a transaction of its own that was rolled back, so repeating it is safe
// and gives the outcome the caller expects.
type retryingPool struct {
	*pgxpool.Pool
}

func (p retryingPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	var tag pgconn.CommandTag
	err := retrySerialization(func() (err error) {
		tag, err = p.Pool.Exec(ctx, sql, args...)
		return err
	})
	return tag, err
}

func (p retryingPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return retryingRow{query: func() pgx.Row { return p.Pool.QueryRow(ctx, sql, args...) }}
}

// retryingRow sends its statement on Scan, where pgx reports the error.
type retryingRow struct {
	query func() pgx.Row
}

func (r retryingRow) Scan(dest ...any) error {
	return retrySerialization(func() error { return r.query().Scan(dest...) })
}

func retrySerialization(run func() error) error {
	for attempt := 1; ; attempt++ {
		err := run()
		var pgErr *pgconn.PgError
		if attempt == maxSerializationAttempts || !errors.As(err, &pgErr) || pgErr.Code != "40001" {
			return err
		}
	}
}

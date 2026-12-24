// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/gonewx/wicket/keymgmt"
	"github.com/gonewx/wicket/session"
	"github.com/gonewx/wicket/storage"
	"github.com/jackc/pgx/v5/pgconn"
)

// expectedOutcomes are errors that report a normal result to the caller, or
// a caller that went away, rather than a failure of the store.
var expectedOutcomes = []error{
	context.Canceled,
	storage.ErrNotFound, storage.ErrDuplicateHandle, storage.ErrVersionConflict,
	session.ErrSessionNotFound,
	keymgmt.ErrRecordNotFound, keymgmt.ErrDuplicateKey, keymgmt.ErrVersionConflict,
}

// logFailure records why op failed. Every exported store method defers it on
// its named error result, because wicket keeps only the Go type of a store
// error. The error text itself is not logged: server messages and details
// can quote a handle or a payload. Only a connection failure, which precedes
// any statement, is logged with its text.
func (b *baseStore) logFailure(op string, errp *error) {
	err := *errp
	if err == nil {
		return
	}
	for _, expected := range expectedOutcomes {
		if errors.Is(err, expected) {
			return
		}
	}
	root := err
	for next := errors.Unwrap(root); next != nil; next = errors.Unwrap(root) {
		root = next
	}
	attrs := []any{"op", op, "error_type", fmt.Sprintf("%T", root)}
	var pgErr *pgconn.PgError
	var connectErr *pgconn.ConnectError
	switch {
	case errors.As(err, &connectErr):
		attrs = append(attrs, "cause", connectErr.Error())
	case errors.As(err, &pgErr):
		attrs = append(attrs, "sqlstate", pgErr.Code, "table", pgErr.TableName, "constraint", pgErr.ConstraintName)
	}
	b.logger.Error("store operation failed", attrs...)
}

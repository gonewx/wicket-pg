// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

// Package store implements the pgx-backed adapters for the wicket port
// families. All store types live in this single package and share one
// unexported base.
//
// Constructor shape: every store type is built by a constructor of the form
//
//	NewXxxStore(pool *pgxpool.Pool, logger *slog.Logger) *XxxStore
//
// A constructor only assembles the shared base; it never creates or closes
// the pool. The pool lifecycle belongs to the host, and a nil logger falls
// back to slog.Default().
//
// Error mapping follows a single rule enforced by the shared base: SQLSTATE
// 23505 (unique violation) maps to the port family's duplicate sentinel,
// pgx.ErrNoRows maps to the port family's missing sentinel, and every other
// infrastructure error is wrapped with %w for errors.Is. Single-record reads
// never return (nil, nil). A lookup key that PostgreSQL text cannot hold (a
// NUL or invalid UTF-8) reads as missing.
//
// A failure that is not one of the port families' sentinels, nor a cancelled
// caller, is logged once at Error level with the method name and the SQLSTATE
// or Go error type, never with a handle, a payload or the server's message.
//
// List methods return an empty, non-nil slice (e.g. []*Xxx{}) when the query
// matches nothing; they do not return a sentinel error for an empty result.
package store

import (
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// verifiedSuiteVersion is the version of the wicket contract suites these
// stores were verified against, reported by every ConformsTo. It is a
// constant of this module rather than the suites' own, which would follow
// whatever wicket release the host builds with and always agree with it.
const verifiedSuiteVersion = "6.0.0"

// errNilRecord is returned for a nil record before any statement is sent.
var errNilRecord = errors.New("nil record")

// baseStore carries the resources shared by every store type: the host-owned
// connection pool, the injected logger, and the payload codec.
type baseStore struct {
	pool   retryingPool
	logger *slog.Logger
	codec  *payloadCodec
}

// newBase assembles the shared base. A nil logger falls back to
// slog.Default(); no new logger instance is constructed.
func newBase(pool *pgxpool.Pool, logger *slog.Logger) baseStore {
	if logger == nil {
		logger = slog.Default()
	}
	return baseStore{
		pool:   retryingPool{pool},
		logger: logger,
		codec:  &payloadCodec{},
	}
}

// nullIfEmpty maps an empty locator value (client id, session id) to nil so
// that pgx writes NULL. NULL never takes part in an equality match, so a
// scoped removal for an empty argument can never select a record that has no
// client or session; non-empty values are written as they are.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

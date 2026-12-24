// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

// Package migrations embeds the schema DDL and applies it on a single
// connection so that every statement lands in that connection's current
// search_path. Hosts call Up and Down explicitly; the package never starts
// background work on its own.
package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var sqlFiles embed.FS

// ErrUnknownVersion reports that schema_migrations records a version this
// build does not carry: the schema was migrated by a newer release.
var ErrUnknownVersion = errors.New("migrations: schema has a version this build does not know")

// Up applies every pending migration file in version order. Each file runs
// in its own transaction on a single pooled connection; versions already
// recorded in schema_migrations are skipped, so repeated calls are
// idempotent. Hosts may call it at the same time: each transaction takes a
// lock scoped to the current schema and re-checks its version under it. A
// schema that records a version unknown to this build fails with
// ErrUnknownVersion before anything is applied.
func Up(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrations: acquire connection: %w", err)
	}
	defer conn.Release()

	var applied map[string]bool
	if err := inLockedTx(ctx, conn.Conn(), func(tx pgx.Tx) error {
		exists, err := isTracked(ctx, tx)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := tx.Exec(ctx, `CREATE TABLE schema_migrations (
				version    text PRIMARY KEY,
				applied_at timestamptz NOT NULL
			)`); err != nil {
				return err
			}
		}
		applied, err = appliedVersions(ctx, tx)
		return err
	}); err != nil {
		return fmt.Errorf("migrations: prepare schema_migrations: %w", err)
	}

	files, err := migrationFiles(".up.sql")
	if err != nil {
		return err
	}
	if err := checkKnown(applied, files); err != nil {
		return err
	}
	for _, name := range files {
		version := versionOf(name)
		if applied[version] {
			continue
		}
		body, err := sqlFiles.ReadFile(name)
		if err != nil {
			return fmt.Errorf("migrations: read %s: %w", name, err)
		}
		if err := applyFile(ctx, conn.Conn(), name, string(body), version); err != nil {
			return err
		}
	}
	return nil
}

// Down rolls back applied migrations in reverse version order, mirroring
// each up file with its down counterpart and removing the bookkeeping rows
// in the same transaction. A database that has never been migrated is a
// no-op. It takes the same lock and refuses unknown versions as Up does.
func Down(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrations: acquire connection: %w", err)
	}
	defer conn.Release()

	var applied map[string]bool
	if err := inLockedTx(ctx, conn.Conn(), func(tx pgx.Tx) error {
		exists, err := isTracked(ctx, tx)
		if err != nil || !exists {
			return err
		}
		applied, err = appliedVersions(ctx, tx)
		return err
	}); err != nil {
		return fmt.Errorf("migrations: read schema_migrations: %w", err)
	}

	files, err := migrationFiles(".down.sql")
	if err != nil {
		return err
	}
	if err := checkKnown(applied, files); err != nil {
		return err
	}
	for i := len(files) - 1; i >= 0; i-- {
		name := files[i]
		version := versionOf(name)
		if !applied[version] {
			continue
		}
		body, err := sqlFiles.ReadFile(name)
		if err != nil {
			return fmt.Errorf("migrations: read %s: %w", name, err)
		}
		if err := revertFile(ctx, conn.Conn(), name, string(body), version); err != nil {
			return err
		}
	}
	return nil
}

func applyFile(ctx context.Context, conn *pgx.Conn, name, body, version string) error {
	err := inLockedTx(ctx, conn, func(tx pgx.Tx) error {
		// Another host may have applied the file while this one waited.
		if done, err := isApplied(ctx, tx, version); err != nil || done {
			return err
		}
		if _, err := tx.Exec(ctx, body); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version, applied_at) VALUES ($1, $2)`,
			version, time.Now().UTC())
		return err
	})
	if err != nil {
		return fmt.Errorf("migrations: apply %s: %w", name, err)
	}
	return nil
}

func revertFile(ctx context.Context, conn *pgx.Conn, name, body, version string) error {
	err := inLockedTx(ctx, conn, func(tx pgx.Tx) error {
		if applied, err := isApplied(ctx, tx, version); err != nil || !applied {
			return err
		}
		// Unrecord the version before running the down file: the file itself
		// drops schema_migrations last, mirroring the up file in reverse.
		if _, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, body)
		return err
	})
	if err != nil {
		return fmt.Errorf("migrations: revert %s: %w", name, err)
	}
	return nil
}

// inLockedTx runs fn in a transaction holding the migration lock of the
// current schema. The isolation level is fixed because a database default
// above READ COMMITTED would take fn's snapshot before the lock is granted.
func inLockedTx(ctx context.Context, conn *pgx.Conn, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`SELECT pg_advisory_xact_lock(hashtextextended('wicket-pg/migrations/' || current_schema(), 0))`); err != nil {
			return fmt.Errorf("lock schema: %w", err)
		}
		return fn(tx)
	})
}

// isApplied reports whether version is recorded. A missing
// schema_migrations table, dropped by a concurrent Down, records nothing.
func isApplied(ctx context.Context, tx pgx.Tx, version string) (bool, error) {
	if exists, err := isTracked(ctx, tx); err != nil || !exists {
		return false, err
	}
	var applied bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&applied)
	return applied, err
}

// isTracked reports whether schema_migrations exists in the current schema.
// It reads the catalog table: name lookups such as to_regclass go through a
// session cache that can still miss what was committed while this
// transaction waited for the lock.
func isTracked(ctx context.Context, tx pgx.Tx) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'schema_migrations')`).Scan(&exists)
	return exists, err
}

// checkKnown fails with ErrUnknownVersion when an applied version has no
// file in this build.
func checkKnown(applied map[string]bool, files []string) error {
	known := make(map[string]bool, len(files))
	for _, name := range files {
		known[versionOf(name)] = true
	}
	for version := range applied {
		if !known[version] {
			return fmt.Errorf("%w: %s", ErrUnknownVersion, version)
		}
	}
	return nil
}

func appliedVersions(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("query applied versions: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("scan applied version: %w", err)
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read applied versions: %w", err)
	}
	return applied, nil
}

func migrationFiles(suffix string) ([]string, error) {
	names, err := fs.Glob(sqlFiles, "*"+suffix)
	if err != nil {
		return nil, fmt.Errorf("migrations: list %s files: %w", suffix, err)
	}
	sort.Strings(names)
	return names, nil
}

// versionOf extracts the version prefix from a migration file name, e.g.
// "000001_init.up.sql" -> "000001".
func versionOf(name string) string {
	if i := strings.IndexByte(name, '_'); i >= 0 {
		return name[:i]
	}
	return name
}

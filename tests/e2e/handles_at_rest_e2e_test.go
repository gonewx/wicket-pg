// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package e2e_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/gonewx/wicket-pg/migrations"
	"github.com/gonewx/wicket-pg/store"
	"github.com/gonewx/wicket/storage/models"
	"github.com/jackc/pgx/v5"
)

// bearerTables are the tables keyed by a value its holder can redeem.
var bearerTables = []string{
	"authorization_codes", "refresh_tokens", "reference_tokens", "device_codes", "backchannel_auth_requests",
}

// storedHandle is the form a handle has in the database, spelled out here
// rather than taken from the store: "sha256:" and the hex SHA-256 digest.
func storedHandle(handle string) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(handle)))
}

// TestE2EBearerHandlesAreNotStored asserts that reading the database yields
// no handle that could be presented to the server, and that the stored key
// itself is not accepted in place of the handle.
func TestE2EBearerHandlesAreNotStored(t *testing.T) {
	pool := newScratchPool(t)
	ctx := t.Context()
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	const handle = "raw-bearer-handle"
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
	codes := store.NewAuthorizationCodeStore(pool, logger)
	refresh := store.NewRefreshTokenStore(pool, logger)
	reference := store.NewReferenceTokenStore(pool, logger)
	devices := store.NewDeviceFlowStore(pool, logger)
	ciba := store.NewBackchannelAuthenticationRequestStore(pool, logger)
	for name, err := range map[string]error{
		"code":      codes.StoreAuthorizationCode(ctx, handle, &models.AuthorizationCode{}),
		"refresh":   refresh.StoreRefreshToken(ctx, handle, &models.RefreshToken{}),
		"reference": reference.StoreReferenceToken(ctx, handle, hardeningReferenceToken("c", "s")),
		"device":    devices.StoreDeviceAuthorization(ctx, handle, "123456789", &models.DeviceCode{}),
		"ciba":      ciba.StoreBackchannelAuthenticationRequest(ctx, handle, &models.BackchannelAuthenticationRequest{RequestId: handle}),
	} {
		if err != nil {
			t.Fatalf("store %s: %v", name, err)
		}
	}

	for _, table := range bearerTables {
		var key, payload string
		if err := pool.QueryRow(ctx, "SELECT handle, payload->>'payload' FROM "+table).Scan(&key, &payload); err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		model, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			t.Fatalf("decode %s payload: %v", table, err)
		}
		if strings.Contains(key, handle) || strings.Contains(string(model), handle) {
			t.Errorf("%s holds the raw handle: key %q, model %s", table, key, model)
		}
	}

	req, err := ciba.FindBackchannelAuthenticationRequest(ctx, handle)
	if err != nil {
		t.Fatalf("FindBackchannelAuthenticationRequest: %v", err)
	}
	if req.RequestId != handle {
		t.Errorf("RequestId read back = %q, want %q", req.RequestId, handle)
	}
	var stored string
	if err := pool.QueryRow(ctx, "SELECT handle FROM refresh_tokens").Scan(&stored); err != nil {
		t.Fatalf("read stored key: %v", err)
	}
	if _, err := refresh.GetRefreshToken(ctx, stored); err == nil {
		t.Error("the stored key is accepted as a refresh token")
	}

	if _, err := devices.FindByUserCode(ctx, "123456789"); err != nil {
		t.Fatalf("FindByUserCode: %v", err)
	}
	if strings.Contains(logged.String(), "12345678") {
		t.Errorf("debug log carries most of the user code: %s", logged.String())
	}
}

// TestE2EMigration000008KeepsStoredHandlesUsable asserts that handles issued
// before the migration still redeem after it, and that applying the
// migration over already converted rows leaves them alone.
func TestE2EMigration000008KeepsStoredHandlesUsable(t *testing.T) {
	pool := newScratchPool(t)
	ctx := t.Context()
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	refresh := store.NewRefreshTokenStore(pool, discardLogger())
	if err := refresh.StoreRefreshToken(ctx, "converted", &models.RefreshToken{ClientId: "c"}); err != nil {
		t.Fatalf("store: %v", err)
	}
	var payload json.RawMessage
	if err := pool.QueryRow(ctx, "SELECT payload FROM refresh_tokens").Scan(&payload); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	for _, sql := range []string{
		"INSERT INTO refresh_tokens (handle, version, payload) VALUES ('legacy-é', 1, $1)",
		"INSERT INTO authorization_codes (handle, payload) VALUES ('legacy-é', $1)",
		"INSERT INTO reference_tokens (handle, payload) VALUES ('legacy-é', $1)",
		"INSERT INTO device_codes (handle, user_code, payload) VALUES ('legacy-é', 'u', $1)",
		"INSERT INTO backchannel_auth_requests (handle, payload) VALUES ('legacy-é', $1)",
	} {
		if _, err := pool.Exec(ctx, sql, payload); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if _, err := pool.Exec(ctx, "DELETE FROM schema_migrations WHERE version = '000008'"); err != nil {
		t.Fatalf("forget 000008: %v", err)
	}
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatalf("Up over raw handles: %v", err)
	}

	const legacy = "legacy-é"
	for name, read := range map[string]func() error{
		"converted refresh token": func() error { _, err := refresh.GetRefreshToken(ctx, "converted"); return err },
		"refresh token":           func() error { _, err := refresh.GetRefreshToken(ctx, legacy); return err },
		"authorization code": func() error {
			_, err := store.NewAuthorizationCodeStore(pool, discardLogger()).GetAuthorizationCode(ctx, legacy)
			return err
		},
		"reference token": func() error {
			_, err := store.NewReferenceTokenStore(pool, discardLogger()).GetReferenceToken(ctx, legacy)
			return err
		},
		"device code": func() error {
			_, err := store.NewDeviceFlowStore(pool, discardLogger()).FindByDeviceCode(ctx, legacy)
			return err
		},
		"CIBA request": func() error {
			_, err := store.NewBackchannelAuthenticationRequestStore(pool, discardLogger()).FindBackchannelAuthenticationRequest(ctx, legacy)
			return err
		},
	} {
		if err := read(); err != nil {
			t.Errorf("%s issued before the migration: %v", name, err)
		}
	}
	for _, table := range bearerTables {
		rows, _ := pool.Query(ctx, "SELECT handle FROM "+table)
		keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		for _, key := range keys {
			if strings.Contains(key, "legacy") {
				t.Errorf("%s still holds the raw handle %q", table, key)
			}
		}
	}
}

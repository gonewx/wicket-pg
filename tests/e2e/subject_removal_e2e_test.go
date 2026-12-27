// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package e2e_test

import (
	"context"
	"testing"
	"time"

	"github.com/gonewx/wicket-pg/migrations"
	"github.com/gonewx/wicket-pg/store"
	"github.com/gonewx/wicket/claims"
	"github.com/gonewx/wicket/storage/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

func principalOf(claimList ...*claims.Claim) *claims.ClaimsPrincipal {
	return claims.NewClaimsPrincipal(claims.WithClaimsPrincipalIdentity(claims.NewClaimsIdentity(
		claims.WithAuthenticationType("test"), claims.WithClaims(claimList))))
}

// subjectColumns reads subject_id and client_id of one row.
func subjectColumns(t *testing.T, pool *pgxpool.Pool, table, handle string) (subject, client *string) {
	t.Helper()
	if err := pool.QueryRow(t.Context(),
		"SELECT subject_id, client_id FROM "+table+" WHERE handle = $1", handle).
		Scan(&subject, &client); err != nil {
		t.Fatalf("read subject columns of %s %s: %v", table, handle, err)
	}
	return subject, client
}

// storeSubjectRecords writes one record per table under handle, all with the
// same claims.
func storeSubjectRecords(t *testing.T, pool *pgxpool.Pool, handle string, claimList ...*claims.Claim) {
	t.Helper()
	ctx, subject := t.Context(), principalOf(claimList...)
	for _, err := range []error{
		store.NewAuthorizationCodeStore(pool, discardLogger()).StoreAuthorizationCode(ctx, handle, &models.AuthorizationCode{
			ClientId: "client-a", Subject: subject, CreationTime: fixedNow, Lifetime: 300}),
		store.NewRefreshTokenStore(pool, discardLogger()).StoreRefreshToken(ctx, handle, &models.RefreshToken{
			ClientId: "client-a", Subject: subject, CreationTime: fixedNow, Lifetime: 300}),
		store.NewReferenceTokenStore(pool, discardLogger()).StoreReferenceToken(ctx, handle, referenceToken("client-a", claimList...)),
		store.NewDeviceFlowStore(pool, discardLogger()).StoreDeviceAuthorization(ctx, handle, "user-"+handle, &models.DeviceCode{
			ClientId: "client-a", Subject: subject, CreationTime: fixedNow, Lifetime: 300}),
		store.NewBackchannelAuthenticationRequestStore(pool, discardLogger()).StoreBackchannelAuthenticationRequest(ctx, handle, &models.BackchannelAuthenticationRequest{
			RequestId: handle, ClientId: "client-a", SubjectId: "login-hint", Subject: subject}),
	} {
		if err != nil {
			t.Fatalf("store %s: %v", handle, err)
		}
	}
}

var subjectTables = []string{"authorization_codes", "refresh_tokens", "reference_tokens", "device_codes", "backchannel_auth_requests"}

// subjectCases are claim lists and the subject_id each must give, on the
// write path and in the backfill alike.
var subjectCases = map[string]struct {
	claims []*claims.Claim
	want   string
}{
	"plain":      {[]*claims.Claim{claim("name", "n"), claim("sub", "alice")}, "alice"},
	"first-sub":  {[]*claims.Claim{claim("sub", "alice"), claim("sub", "bob")}, "alice"},
	"no-sub":     {[]*claims.Claim{claim("name", "alice")}, ""},
	"non-string": {[]*claims.Claim{{Type: "sub", Value: 7}, claim("sub", "bob")}, ""},
	"unicode":    {[]*claims.Claim{claim("sub", "用户 <1> \\ \"q\"")}, "用户 <1> \\ \"q\""},
	// jsonb rejects the escape encoding/json writes for a NUL.
	"nul-elsewhere": {[]*claims.Claim{claim("name", "a\x00\x00b\\\x00"), claim("sub", "alice")}, "alice"},
}

// TestE2ESubjectColumns asserts that every write path stores the subject the
// ports match on, and that the backfill of 000008 derives the same values
// from rows written before it.
func TestE2ESubjectColumns(t *testing.T) {
	pool := newScratchPool(t)
	ctx := t.Context()
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	for name, tc := range subjectCases {
		storeSubjectRecords(t, pool, name, tc.claims...)
	}
	check := func(stage string) {
		t.Helper()
		for _, table := range subjectTables {
			for name, tc := range subjectCases {
				subject, client := subjectColumns(t, pool, table, name)
				assertLocator(t, stage+" "+table+" "+name+" subject_id", subject, tc.want)
				assertLocator(t, stage+" "+table+" "+name+" client_id", client, "client-a")
			}
		}
	}
	check("written")

	for _, table := range subjectTables {
		if _, err := pool.Exec(ctx, "DROP INDEX idx_"+table+"_subject_client"); err != nil {
			t.Fatalf("drop index of %s: %v", table, err)
		}
		if _, err := pool.Exec(ctx, "ALTER TABLE "+table+" DROP COLUMN subject_id"); err != nil {
			t.Fatalf("drop subject_id of %s: %v", table, err)
		}
	}
	for _, table := range []string{"device_codes", "backchannel_auth_requests"} {
		if _, err := pool.Exec(ctx, "ALTER TABLE "+table+" DROP COLUMN client_id"); err != nil {
			t.Fatalf("drop client_id of %s: %v", table, err)
		}
	}
	if _, err := pool.Exec(ctx, "DELETE FROM schema_migrations WHERE version = '000008'"); err != nil {
		t.Fatalf("forget 000008: %v", err)
	}
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatalf("Up over existing rows: %v", err)
	}
	check("backfilled")

	n, err := store.NewRefreshTokenStore(pool, discardLogger()).RemoveRefreshTokensBySubject(ctx, "alice")
	assertRemoved(t, "RemoveRefreshTokensBySubject over backfilled rows", n, err, 3)
}

// TestE2ERefreshSubjectRemovalWaitsForStore asserts that a removal by subject
// does not run past a token of that subject whose insert is not committed
// yet: it waits and then removes that token too. Other subjects do not wait.
func TestE2ERefreshSubjectRemovalWaitsForStore(t *testing.T) {
	pool := newScratchPool(t)
	ctx := t.Context()
	if err := migrations.Up(ctx, pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	tokens := store.NewRefreshTokenStore(pool, discardLogger())

	// A row lock on the handle holds the insert back after it has taken the
	// lock of its subject.
	blocker, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = blocker.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := blocker.Exec(ctx,
		"INSERT INTO refresh_tokens (handle, version, payload) VALUES ($1, 1, '{}')", "successor"); err != nil {
		t.Fatalf("block handle: %v", err)
	}
	stored := make(chan error, 1)
	go func() {
		stored <- tokens.StoreRefreshToken(ctx, "successor", &models.RefreshToken{
			ClientId: "client-a", Subject: principalOf(claim("sub", "alice")), CreationTime: fixedNow, Lifetime: 300})
	}()
	waitForLockWaiters(t, pool, 1)

	if n, err := tokens.RemoveRefreshTokensBySubject(ctx, "bob"); n != 0 || err != nil {
		t.Fatalf("removal of another subject = (%d, %v), want (0, nil)", n, err)
	}
	type result struct {
		n   int
		err error
	}
	removed := make(chan result, 1)
	go func() {
		n, err := tokens.RemoveRefreshTokensBySubject(ctx, "alice")
		removed <- result{n, err}
	}()
	waitForLockWaiters(t, pool, 2)
	if err := blocker.Rollback(ctx); err != nil {
		t.Fatalf("release handle: %v", err)
	}
	if err := <-stored; err != nil {
		t.Fatalf("StoreRefreshToken: %v", err)
	}
	if got := <-removed; got.n != 1 || got.err != nil {
		t.Fatalf("removal = (%d, %v), want the concurrently stored token removed", got.n, got.err)
	}
}

// waitForLockWaiters returns once n sessions of this database wait for a lock.
func waitForLockWaiters(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		var waiting int
		if err := pool.QueryRow(t.Context(),
			"SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
			t.Fatalf("read lock waiters: %v", err)
		}
		if waiting >= n {
			return
		}
	}
	t.Fatalf("no %d sessions waiting for a lock", n)
}

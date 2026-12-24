// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package e2e_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gonewx/wicket-pg/migrations"
	"github.com/gonewx/wicket-pg/store"
	"github.com/gonewx/wicket/claims"
	"github.com/gonewx/wicket/keymgmt"
	"github.com/gonewx/wicket/session"
	"github.com/gonewx/wicket/storage"
	"github.com/gonewx/wicket/storage/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func hardeningReferenceToken(client, subject string) *models.Token {
	return &models.Token{ClientId: client, CreationTime: fixedNow, Lifetime: 3600, Claims: []*claims.Claim{
		claims.NewClaim(claims.WithClaimType("sub"), claims.WithClaimValue(subject)),
	}}
}

// TestE2EReferenceTokenRevocationIgnoresOtherClients asserts that a record
// of another client that cannot be decoded does not block a revocation.
func TestE2EReferenceTokenRevocationIgnoresOtherClients(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	s := store.NewReferenceTokenStore(pool, discardLogger())
	for handle, token := range map[string]*models.Token{
		"mine":          hardeningReferenceToken("client-a", "alice"),
		"other-subject": hardeningReferenceToken("client-a", "bob"),
		"no-client":     hardeningReferenceToken("", "alice"),
	} {
		if err := s.StoreReferenceToken(t.Context(), handle, token); err != nil {
			t.Fatalf("store %s: %v", handle, err)
		}
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO reference_tokens (handle, client_id, payload)
		VALUES ('broken', 'client-z', '{"version":1,"dataProtected":false,"payload":"!!"}')`); err != nil {
		t.Fatalf("insert undecodable row: %v", err)
	}

	if err := s.RemoveReferenceTokens(t.Context(), "alice", "client-a"); err != nil {
		t.Fatalf("RemoveReferenceTokens: %v", err)
	}
	if _, err := s.GetReferenceToken(t.Context(), "mine"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("revoked token: err = %v, want ErrNotFound", err)
	}
	for _, kept := range []string{"other-subject", "no-client"} {
		if _, err := s.GetReferenceToken(t.Context(), kept); err != nil {
			t.Errorf("token %s: %v, want it kept", kept, err)
		}
	}

	// An empty client id selects the tokens stored without a client.
	if err := s.RemoveReferenceTokens(t.Context(), "alice", ""); err != nil {
		t.Fatalf("RemoveReferenceTokens without client: %v", err)
	}
	if _, err := s.GetReferenceToken(t.Context(), "no-client"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("token without client: err = %v, want ErrNotFound", err)
	}
}

// TestE2EUnstorableHandleReadsAsMissing asserts that a request-supplied
// value PostgreSQL text cannot hold is a miss, not an infrastructure error.
func TestE2EUnstorableHandleReadsAsMissing(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	ctx := t.Context()
	devices := store.NewDeviceFlowStore(pool, discardLogger())
	clients := store.NewClientRegistrationStore(pool, discardLogger())
	pushed := store.NewPushedAuthorizationRequestStore(pool, discardLogger())
	codes := store.NewAuthorizationCodeStore(pool, discardLogger())
	reads := map[string]struct {
		missing error
		read    func(string) error
	}{
		"GetAuthorizationCode":  {storage.ErrNotFound, func(h string) error { _, err := codes.GetAuthorizationCode(ctx, h); return err }},
		"TakeAuthorizationCode": {storage.ErrNotFound, func(h string) error { _, err := codes.TakeAuthorizationCode(ctx, h); return err }},
		"GetRefreshToken": {storage.ErrNotFound, func(h string) error {
			_, err := store.NewRefreshTokenStore(pool, discardLogger()).GetRefreshToken(ctx, h)
			return err
		}},
		"GetReferenceToken": {storage.ErrNotFound, func(h string) error {
			_, err := store.NewReferenceTokenStore(pool, discardLogger()).GetReferenceToken(ctx, h)
			return err
		}},
		"FindByDeviceCode": {storage.ErrNotFound, func(h string) error { _, err := devices.FindByDeviceCode(ctx, h); return err }},
		"FindByUserCode":   {storage.ErrNotFound, func(h string) error { _, err := devices.FindByUserCode(ctx, h); return err }},
		"TakeByDeviceCode": {storage.ErrNotFound, func(h string) error { _, err := devices.TakeByDeviceCode(ctx, h); return err }},
		"FindBackchannelAuthenticationRequest": {storage.ErrNotFound, func(h string) error {
			_, err := store.NewBackchannelAuthenticationRequestStore(pool, discardLogger()).FindBackchannelAuthenticationRequest(ctx, h)
			return err
		}},
		"TakePushedAuthorizationRequest": {storage.ErrNotFound, func(h string) error { _, err := pushed.TakePushedAuthorizationRequest(ctx, h); return err }},
		"FindClientById":                 {storage.ErrNotFound, func(h string) error { _, err := clients.FindClientById(ctx, h); return err }},
		"GetSession": {session.ErrSessionNotFound, func(h string) error {
			_, err := store.NewSessionStore(pool, discardLogger()).GetSession(ctx, h)
			return err
		}},
	}
	for label, handle := range map[string]string{"NUL": "abc\x00def", "invalid UTF-8": "abc\xff\xfe"} {
		for name, tc := range reads {
			if err := tc.read(handle); !errors.Is(err, tc.missing) {
				t.Errorf("%s with %s: err = %v, want %v", name, label, err, tc.missing)
			}
		}
		found, err := clients.FindClientsByAllowedOrigin(ctx, "https://"+handle)
		if err != nil || found == nil || len(found) != 0 {
			t.Errorf("FindClientsByAllowedOrigin with %s = (%v, %v), want an empty slice", label, found, err)
		}
	}
}

// TestE2EWritesWorkInEveryQueryExecMode covers the modes pools behind a
// connection pooler without prepared statement support have to use.
func TestE2EWritesWorkInEveryQueryExecMode(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	for _, mode := range []pgx.QueryExecMode{
		pgx.QueryExecModeCacheStatement, pgx.QueryExecModeCacheDescribe, pgx.QueryExecModeDescribeExec,
		pgx.QueryExecModeExec, pgx.QueryExecModeSimpleProtocol,
	} {
		t.Run(mode.String(), func(t *testing.T) {
			cfg := pool.Config()
			cfg.ConnConfig.DefaultQueryExecMode = mode
			p, err := pgxpool.NewWithConfig(t.Context(), cfg)
			if err != nil {
				t.Fatalf("pool: %v", err)
			}
			defer p.Close()
			ctx, id, log := t.Context(), mode.String(), discardLogger()
			step := func(op string, err error) {
				t.Helper()
				if err != nil {
					t.Errorf("%s: %v", op, err)
				}
			}

			codes := store.NewAuthorizationCodeStore(p, log)
			step("StoreAuthorizationCode", codes.StoreAuthorizationCode(ctx, id, &models.AuthorizationCode{ClientId: id}))
			_, err = codes.TakeAuthorizationCode(ctx, id)
			step("TakeAuthorizationCode", err)
			refresh := store.NewRefreshTokenStore(p, log)
			step("StoreRefreshToken", refresh.StoreRefreshToken(ctx, id, &models.RefreshToken{ClientId: id, SessionId: id}))
			step("UpdateRefreshToken", refresh.UpdateRefreshToken(ctx, id, &models.RefreshToken{ClientId: id, SessionId: id}, 1))
			_, err = refresh.RemoveOnlineRefreshTokensBySession(ctx, id)
			step("RemoveOnlineRefreshTokensBySession", err)
			reference := store.NewReferenceTokenStore(p, log)
			step("StoreReferenceToken", reference.StoreReferenceToken(ctx, id, hardeningReferenceToken(id, id)))
			step("RemoveReferenceTokens", reference.RemoveReferenceTokens(ctx, id, id))
			step("StoreUserConsent", store.NewUserConsentStore(p, log).StoreUserConsent(ctx, &models.Consent{SubjectId: id, ClientId: id}))
			step("PersistedGrant.Store", store.NewPersistedGrantStore(p, log).Store(ctx, &models.PersistedGrant{Key: id, ClientId: id, Type: "t"}))
			devices := store.NewDeviceFlowStore(p, log)
			step("StoreDeviceAuthorization", devices.StoreDeviceAuthorization(ctx, id, id, &models.DeviceCode{ClientId: id}))
			step("UpdateByUserCode", devices.UpdateByUserCode(ctx, id, &models.DeviceCode{ClientId: id}, 1))
			ciba := store.NewBackchannelAuthenticationRequestStore(p, log)
			step("StoreBackchannel", ciba.StoreBackchannelAuthenticationRequest(ctx, id, &models.BackchannelAuthenticationRequest{}))
			step("UpdateBackchannel", ciba.UpdateBackchannelAuthenticationRequest(ctx, id, &models.BackchannelAuthenticationRequest{}, 1))
			step("StorePushed", store.NewPushedAuthorizationRequestStore(p, log).StorePushedAuthorizationRequest(ctx, id,
				&models.PushedAuthorizationRequest{ClientId: id, CreationTime: fixedNow, EntryExpiration: fixedNow, RetentionExpiration: fixedNow}))
			clients := store.NewClientRegistrationStore(p, log)
			client := models.NewClient()
			client.ClientId = id
			client.AllowedCorsOrigins = []string{"https://a.example"}
			_, err = clients.RegisterClient(ctx, &models.ClientRegistration{Client: client, RegistrationTime: fixedNow})
			step("RegisterClient", err)
			_, err = clients.UpdateClientRegistration(ctx, &models.ClientRegistration{Client: client, RegistrationTime: fixedNow}, 1)
			step("UpdateClientRegistration", err)
			sessions := store.NewSessionStore(p, log)
			step("CreateSession", sessions.CreateSession(ctx, &session.Record{SessionID: id, SubjectID: id}))
			step("UpdateSession", sessions.UpdateSession(ctx, &session.Record{SessionID: id, SubjectID: id}))
			_, err = sessions.RenewSession(ctx, id, fixedNow, fixedNow)
			step("RenewSession", err)
			keys := store.NewKeyRecordStore(p, log)
			record := &keymgmt.Record{Handle: id, PublicID: id, Phase: keymgmt.PhaseRetired}
			step("KeyRecord.Create", keys.Create(ctx, record))
			step("KeyRecord.Update", keys.Update(ctx, record, 1))
			_, err = codes.GetAuthorizationCode(ctx, "abc\x00def")
			if !errors.Is(err, storage.ErrNotFound) {
				t.Errorf("read with NUL: %v, want ErrNotFound", err)
			}
		})
	}
}

// TestE2EPersistedGrantFilterMustSelect asserts that a filter without any
// condition is refused instead of selecting every grant.
func TestE2EPersistedGrantFilterMustSelect(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	s := store.NewPersistedGrantStore(pool, discardLogger())
	if err := s.Store(t.Context(), &models.PersistedGrant{Key: "keep", ClientId: "c", Type: "t"}); err != nil {
		t.Fatalf("Store: %v", err)
	}
	for name, filter := range map[string]*storage.PersistedGrantFilter{"nil": nil, "empty": {}} {
		if err := s.RemoveAll(t.Context(), filter); err == nil {
			t.Errorf("RemoveAll with %s filter succeeded, want an error", name)
		}
		if _, err := s.GetAll(t.Context(), filter); err == nil {
			t.Errorf("GetAll with %s filter succeeded, want an error", name)
		}
	}
	if _, err := s.Get(t.Context(), "keep"); err != nil {
		t.Errorf("grant after refused removals: %v, want it kept", err)
	}
}

// TestE2EUpConcurrentHosts asserts that hosts starting together all get a
// migrated schema, on an empty database and with one pending migration, and
// that concurrent Down calls all succeed.
func TestE2EUpConcurrentHosts(t *testing.T) {
	pool := newScratchPool(t)
	together := func(t *testing.T, run func(context.Context, *pgxpool.Pool) error) {
		t.Helper()
		const hosts = 4
		start := make(chan struct{})
		errs := make([]error, hosts)
		var wg sync.WaitGroup
		for i := range hosts {
			p, err := pgxpool.NewWithConfig(t.Context(), pool.Config())
			if err != nil {
				t.Fatalf("pool: %v", err)
			}
			defer p.Close()
			if err := p.Ping(t.Context()); err != nil {
				t.Fatalf("ping: %v", err)
			}
			wg.Go(func() { <-start; errs[i] = run(t.Context(), p) })
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Errorf("host %d: %v", i, err)
			}
		}
	}
	together(t, migrations.Up)

	down, err := os.ReadFile(filepath.Join("..", "..", "migrations", "000007_version_guards_session_renewed.down.sql"))
	if err != nil {
		t.Fatalf("read down file: %v", err)
	}
	if _, err := pool.Exec(t.Context(), string(down)); err != nil {
		t.Fatalf("revert 000007: %v", err)
	}
	if _, err := pool.Exec(t.Context(), "DELETE FROM schema_migrations WHERE version = '000007'"); err != nil {
		t.Fatalf("unrecord 000007: %v", err)
	}
	together(t, migrations.Up)
	together(t, migrations.Down)
}

// TestE2EUnknownVersionRefused asserts that a build older than the schema
// neither starts on it nor reverts it as if the schema were its own.
func TestE2EUnknownVersionRefused(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if _, err := pool.Exec(t.Context(), "INSERT INTO schema_migrations (version, applied_at) VALUES ('000099', $1)", fixedNow); err != nil {
		t.Fatalf("record future version: %v", err)
	}
	if err := migrations.Up(t.Context(), pool); !errors.Is(err, migrations.ErrUnknownVersion) {
		t.Errorf("Up = %v, want ErrUnknownVersion", err)
	}
	if err := migrations.Down(t.Context(), pool); !errors.Is(err, migrations.ErrUnknownVersion) {
		t.Errorf("Down = %v, want ErrUnknownVersion", err)
	}
	var kept bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('refresh_tokens') IS NOT NULL").Scan(&kept); err != nil || !kept {
		t.Errorf("tables after a refused Down: kept = %v, err = %v", kept, err)
	}
}

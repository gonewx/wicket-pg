// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package e2e_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gonewx/wicket"
	"github.com/gonewx/wicket-pg/migrations"
	"github.com/gonewx/wicket-pg/store"
	"github.com/gonewx/wicket/di"
	"github.com/gonewx/wicket/hosting"
	"github.com/gonewx/wicket/server"
	servicesmemory "github.com/gonewx/wicket/services/memory"
	"github.com/gonewx/wicket/storage"
	"github.com/gonewx/wicket/storage/memory"
	"github.com/gonewx/wicket/storage/models"
	"github.com/gonewx/wicket/tokens"
	"github.com/gonewx/wicket/utils"
	contexts "github.com/gonewx/wicket/validators/contexts"
	vmodels "github.com/gonewx/wicket/validators/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// passwordUser accepts one fixed user.
type passwordUser struct{}

func (passwordUser) Validate(c *contexts.ResourceOwnerPasswordValidationContext) error {
	if c.UserName == "alice" && c.Password == "test" {
		c.Result = vmodels.NewGrantValidationResult(vmodels.WithGrantValidationResultSubject(
			"alice", "password", time.Now(), nil, wicket.LocalIdentityProvider, nil))
	}
	return nil
}

// wicketHost is a running host and the calls the tests make to it.
type wicketHost struct {
	post   func(path, user string, form url.Values) (int, map[string]any)
	active func(token any) any
}

// newWicketHost assembles a wicket host the way the README shows, with every
// required store from this module and no in-memory store fallback.
func newWicketHost(t *testing.T, pool *pgxpool.Pool, handles storage.HandleStorage) wicketHost {
	t.Helper()
	logger := discardLogger()

	root, err := di.NewRoot()
	if err != nil {
		t.Fatalf("NewRoot: %v", err)
	}
	t.Cleanup(func() { _ = root.Close() })
	cfg := root.ServerConfig()
	cfg.SetLogger(logger)
	cfg.SetHandleStorage(handles)
	cfg.SetAuthorizationCodeStore(store.NewAuthorizationCodeStore(pool, logger))
	cfg.SetRefreshTokenStore(store.NewRefreshTokenStore(pool, logger))
	cfg.SetReferenceTokenStore(store.NewReferenceTokenStore(pool, logger))
	cfg.SetUserConsentStore(store.NewUserConsentStore(pool, logger))
	cfg.SetPersistedGrantStore(store.NewPersistedGrantStore(pool, logger))
	cfg.SetDeviceFlowStore(store.NewDeviceFlowStore(pool, logger))
	cfg.SetBackchannelAuthenticationRequestStore(store.NewBackchannelAuthenticationRequestStore(pool, logger))
	cfg.SetSessionStore(store.NewSessionStore(pool, logger))
	cfg.SetRecordStore(store.NewKeyRecordStore(pool, logger))
	cfg.SetDistributedCache(servicesmemory.NewMemoryDistributedCache())

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	credential, err := tokens.NewSigningCredentials(key, tokens.WithAlgorithm("RS256"), tokens.WithKid("test"))
	if err != nil {
		t.Fatalf("signing credentials: %v", err)
	}
	cfg.SetSigningCredentialStores([]storage.SigningCredentialStore{memory.NewMemorySigningCredentialStore(credential)})

	secret := func() []*models.Secret {
		s := models.NewSecret()
		s.Value = utils.Sha256("secret")
		return []*models.Secret{s}
	}
	client := models.NewClient()
	client.ClientId = "client"
	client.ClientSecrets = secret()
	if err := client.SetAllowedGrantTypes(wicket.GrantTypesPassword); err != nil {
		t.Fatalf("grant types: %v", err)
	}
	client.AllowOfflineAccess = true
	client.AllowedScopes = []string{"api"}
	client.AccessTokenType = wicket.AccessTokenTypeReference
	cfg.SetClients([]*models.Client{client})
	scope := models.NewApiScope()
	scope.Name = "api"
	resource := models.NewApiResource()
	resource.Name = "api-resource"
	resource.Scopes = []string{"api"}
	resource.ApiSecrets = secret()
	cfg.SetApiScopes([]*models.ApiScope{scope})
	cfg.SetApiResources([]*models.ApiResource{resource})
	cfg.SetResourceOwnerValidator(passwordUser{})
	cfg.Freeze()

	srv, err := server.DefaultServer(root)
	if err != nil {
		t.Fatalf("DefaultServer: %v", err)
	}
	web := httptest.NewServer(hosting.ScopeMiddleware(root)(srv.UseWicket()(http.NotFoundHandler())))
	t.Cleanup(web.Close)

	post := func(path, user string, form url.Values) (int, map[string]any) {
		t.Helper()
		form.Set("client_id", user)
		form.Set("client_secret", "secret")
		resp, err := http.PostForm(web.URL+path, form)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		defer func() { _ = resp.Body.Close() }()
		var body map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, body
	}
	active := func(token any) any {
		t.Helper()
		status, body := post("/connect/introspect", "api-resource", url.Values{"token": {token.(string)}})
		if status != http.StatusOK {
			t.Fatalf("introspect = %d %v", status, body)
		}
		return body["active"]
	}
	return wicketHost{post: post, active: active}
}

// TestE2EWicketHostRunsOnTheStores drives a token through issue, refresh,
// introspection and revocation over HTTP, once for each way wicket can key
// the handles it gives to the stores.
func TestE2EWicketHostRunsOnTheStores(t *testing.T) {
	for name, handles := range map[string]storage.HandleStorage{
		"Raw": storage.HandleStorageRaw, "Hashed": storage.HandleStorageHashed, "HashedOnly": storage.HandleStorageHashedOnly,
	} {
		t.Run(name, func(t *testing.T) {
			pool := newScratchPool(t)
			if err := migrations.Up(t.Context(), pool); err != nil {
				t.Fatalf("Up: %v", err)
			}
			runTokenLifecycle(t, newWicketHost(t, pool, handles))
		})
	}
}

// TestE2EWicketHostFindsRecordsKeyedByRawHandle asserts that a host that
// hashes handles redeems a refresh token stored before it did so.
func TestE2EWicketHostFindsRecordsKeyedByRawHandle(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	issued := issueTokens(t, newWicketHost(t, pool, storage.HandleStorageRaw))
	host := newWicketHost(t, pool, storage.HandleStorageHashed)
	if host.active(issued["access_token"]) != true {
		t.Error("access token stored under its raw handle is not active")
	}
	if status, body := host.post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {issued["refresh_token"].(string)}}); status != http.StatusOK {
		t.Errorf("refresh = %d %v, want 200", status, body)
	}
}

// TestE2EWicketRekeyStatementFitsTheTables asserts that the statement wicket's
// guide gives for hashing the keys of old records works on the handle column:
// afterwards a host that only looks for hashed keys redeems the tokens.
func TestE2EWicketRekeyStatementFitsTheTables(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	issued := issueTokens(t, newWicketHost(t, pool, storage.HandleStorageRaw))
	for table, kind := range map[string]storage.HandleKind{
		"refresh_tokens": storage.HandleKindRefreshToken, "reference_tokens": storage.HandleKindReferenceToken,
	} {
		if _, err := pool.Exec(t.Context(), "UPDATE "+table+" SET handle = 'wicketh1_' || translate(rtrim(encode(sha256(convert_to("+
			"'wicket.handle.v1:"+string(kind)+":' || handle, 'UTF8')), 'base64'), '='), '+/', '-_') "+
			`WHERE handle NOT LIKE 'wicketh1\_%'`); err != nil {
			t.Fatalf("rekey %s: %v", table, err)
		}
	}
	host := newWicketHost(t, pool, storage.HandleStorageHashedOnly)
	if host.active(issued["access_token"]) != true {
		t.Error("access token is not active after its key was hashed")
	}
	if status, body := host.post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {issued["refresh_token"].(string)}}); status != http.StatusOK {
		t.Errorf("refresh = %d %v, want 200", status, body)
	}
}

func issueTokens(t *testing.T, host wicketHost) map[string]any {
	t.Helper()
	status, issued := host.post("/connect/token", "client", url.Values{
		"grant_type": {"password"}, "username": {"alice"}, "password": {"test"}, "scope": {"api offline_access"}})
	if status != http.StatusOK || issued["refresh_token"] == nil || issued["access_token"] == nil {
		t.Fatalf("token = %d %v", status, issued)
	}
	return issued
}

func runTokenLifecycle(t *testing.T, host wicketHost) {
	t.Helper()
	issued := issueTokens(t, host)
	if host.active(issued["access_token"]) != true {
		t.Error("issued access token is not active")
	}

	status, refreshed := host.post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {issued["refresh_token"].(string)}})
	if status != http.StatusOK || refreshed["access_token"] == nil {
		t.Fatalf("refresh = %d %v", status, refreshed)
	}
	current := refreshed["refresh_token"].(string)
	if status, body := host.post("/connect/revocation", "client", url.Values{
		"token": {current}, "token_type_hint": {"refresh_token"}}); status != http.StatusOK {
		t.Fatalf("revocation = %d %v", status, body)
	}
	if host.active(refreshed["access_token"]) != false {
		t.Error("access token still active after its refresh token was revoked")
	}
	if status, body := host.post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {current}}); status != http.StatusBadRequest {
		t.Errorf("redeeming a revoked refresh token = %d %v, want 400", status, body)
	}
	// Unstorable request values are ordinary misses end to end.
	if status, body := host.post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {"abc\x00def"}}); status != http.StatusBadRequest {
		t.Errorf("refresh token with NUL = %d %v, want 400", status, body)
	}
}

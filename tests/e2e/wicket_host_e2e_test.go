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

// TestE2EWicketHostRunsOnTheStores assembles a wicket host the way the
// README shows, with every required store from this module and no in-memory
// store fallback, and drives a token through issue, refresh, introspection
// and revocation over HTTP.
func TestE2EWicketHostRunsOnTheStores(t *testing.T) {
	pool := newScratchPool(t)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatalf("Up: %v", err)
	}
	logger := discardLogger()

	root, err := di.NewRoot()
	if err != nil {
		t.Fatalf("NewRoot: %v", err)
	}
	t.Cleanup(func() { _ = root.Close() })
	cfg := root.ServerConfig()
	cfg.SetLogger(logger)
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
	host := httptest.NewServer(hosting.ScopeMiddleware(root)(srv.UseWicket()(http.NotFoundHandler())))
	t.Cleanup(host.Close)

	post := func(path, user string, form url.Values) (int, map[string]any) {
		t.Helper()
		form.Set("client_id", user)
		form.Set("client_secret", "secret")
		resp, err := http.PostForm(host.URL+path, form)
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

	status, issued := post("/connect/token", "client", url.Values{
		"grant_type": {"password"}, "username": {"alice"}, "password": {"test"}, "scope": {"api offline_access"}})
	if status != http.StatusOK || issued["refresh_token"] == nil || issued["access_token"] == nil {
		t.Fatalf("token = %d %v", status, issued)
	}
	if active(issued["access_token"]) != true {
		t.Error("issued access token is not active")
	}

	status, refreshed := post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {issued["refresh_token"].(string)}})
	if status != http.StatusOK || refreshed["access_token"] == nil {
		t.Fatalf("refresh = %d %v", status, refreshed)
	}
	current := refreshed["refresh_token"].(string)
	if status, body := post("/connect/revocation", "client", url.Values{
		"token": {current}, "token_type_hint": {"refresh_token"}}); status != http.StatusOK {
		t.Fatalf("revocation = %d %v", status, body)
	}
	if active(refreshed["access_token"]) != false {
		t.Error("access token still active after its refresh token was revoked")
	}
	if status, body := post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {current}}); status != http.StatusBadRequest {
		t.Errorf("redeeming a revoked refresh token = %d %v, want 400", status, body)
	}
	// Unstorable request values are ordinary misses end to end.
	if status, body := post("/connect/token", "client", url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {"abc\x00def"}}); status != http.StatusBadRequest {
		t.Errorf("refresh token with NUL = %d %v, want 400", status, body)
	}
}

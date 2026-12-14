package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mnglib/auth/internal/domain"
	authhttp "mnglib/auth/internal/infrastructure/http"
)

func TestInternalRoleCredentialRequiredAtStartup(t *testing.T) {
	t.Setenv("SERVICE_ROLE_TOKEN", "")
	if _, err := serviceRoleToken(); err == nil {
		t.Fatal("Auth must reject startup without an internal service credential")
	}
	t.Setenv("SERVICE_ROLE_TOKEN", "development-only-test-secret")
	if token, err := serviceRoleToken(); err != nil || token != "development-only-test-secret" {
		t.Fatalf("expected configured credential, got token present=%v err=%v", token != "", err)
	}
}

func TestBrowserSessionConfigRequiresExplicitOriginAndLocalMode(t *testing.T) {
	t.Setenv("WEB_ORIGIN", "")
	if _, err := browserSessionConfig(time.Hour); err == nil {
		t.Fatal("browser session cannot start without exact allowed origin")
	}
	t.Setenv("WEB_ORIGIN", "http://localhost:3000")
	if _, err := browserSessionConfig(time.Hour); err == nil {
		t.Fatal("HTTP origin requires explicit localhost mode")
	}
	t.Setenv("AUTH_INSECURE_LOCAL_COOKIES", "1")
	if _, err := browserSessionConfig(time.Hour); err != nil {
		t.Fatal(err)
	}
}

func TestAuthRefusesToStartWithoutPersistentSigningKey(t *testing.T) {
	t.Setenv("AUTH_PRIVATE_KEY_FILE", "")
	if _, err := serviceSigningKeys(15 * time.Minute); err == nil {
		t.Fatal("Auth must not generate a new signing key on startup")
	}
	t.Setenv("AUTH_PRIVATE_KEY_FILE", "missing-private-key.pem")
	if _, err := serviceSigningKeys(15 * time.Minute); err == nil {
		t.Fatal("Auth must fail if the configured signing key file is missing")
	}
}

type legacyTokenSessions struct{ lastToken string }

func (*legacyTokenSessions) Register(context.Context, string, string, string) (domain.PublicUser, error) {
	return domain.PublicUser{}, nil
}
func (*legacyTokenSessions) Login(context.Context, string, string) (domain.TokenPair, error) {
	return domain.TokenPair{}, nil
}
func (s *legacyTokenSessions) Refresh(_ context.Context, token string) (domain.TokenPair, error) {
	s.lastToken = token
	return domain.TokenPair{AccessToken: "mobile-access", RefreshToken: "mobile-rotated"}, nil
}
func (s *legacyTokenSessions) Logout(_ context.Context, token string) error {
	s.lastToken = token
	return nil
}
func (*legacyTokenSessions) JWKS() []byte { return nil }

func TestNonBrowserTokenBodyContractRemainsAvailable(t *testing.T) {
	svc := &legacyTokenSessions{}
	router := authhttp.NewRouter(authhttp.NewHandler(svc))
	refresh := httptest.NewRequest(http.MethodPost, "/auth/refresh",
		strings.NewReader(`{"refreshToken":"mobile-original"}`))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, refresh)
	var response struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil ||
		svc.lastToken != "mobile-original" ||
		response.AccessToken != "mobile-access" || response.RefreshToken != "mobile-rotated" {
		t.Fatalf("non-browser refresh contract changed: status=%d", w.Code)
	}
	logout := httptest.NewRequest(http.MethodPost, "/auth/logout",
		strings.NewReader(`{"refreshToken":"mobile-rotated"}`))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, logout)
	if w.Code != http.StatusNoContent || svc.lastToken != "mobile-rotated" {
		t.Fatalf("non-browser logout contract changed: status=%d", w.Code)
	}
}

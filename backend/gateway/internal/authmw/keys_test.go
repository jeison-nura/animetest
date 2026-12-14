package authmw

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestVerifiedIdentityRemovesCallerSuppliedUserHeaders(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	store := &KeyStore{keys: map[string]*rsa.PublicKey{"test": &key.PublicKey}}
	claims := jwt.MapClaims{"sub": "trusted-user", "exp": time.Now().Add(time.Minute).Unix()}
	signed := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed.Header["kid"] = "test"
	token, err := signed.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	verifier := NewVerifier(store)
	called := false
	handler := verifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get("X-User-Id") != "trusted-user" ||
			r.Header.Get("X-User-Email") != "" ||
			r.Header.Get("X-User-Role") != "" ||
			r.Header.Get("X-User-Arbitrary") != "" {
			t.Error("forwarded caller-controlled identity headers")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/sources/12", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("X-User-Id", "attacker")
	request.Header.Set("X-User-Email", "attacker@example.test")
	request.Header.Set("X-User-Role", "admin")
	request.Header.Set("X-User-Arbitrary", "spoofed")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if !called || response.Code != http.StatusNoContent {
		t.Fatalf("expected verified request, got called=%v status=%d", called, response.Code)
	}

	called = false
	request.Header.Set("Authorization", "Bearer invalid")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if called || response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token must not reach service, got called=%v status=%d", called, response.Code)
	}
}

func TestGatewayKeepsVerifyingOldAndNewTokensDuringJWKSOverlap(t *testing.T) {
	oldKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	newKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var rotated atomic.Bool
	jwkFor := func(kid string, pub *rsa.PublicKey) jwk {
		return jwk{
			Kid: kid, Kty: "RSA", Use: "sig", Alg: "RS256",
			N: base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys := []jwk{jwkFor("old", &oldKey.PublicKey)}
		if rotated.Load() {
			keys = append(keys, jwkFor("new", &newKey.PublicKey))
		}
		json.NewEncoder(w).Encode(jwksDocument{Keys: keys})
	}))
	defer server.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := NewKeyStore(server.URL, time.Minute, logger)
	if err := store.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	sign := func(kid string, key *rsa.PrivateKey) string {
		t.Helper()
		token := jwt.NewWithClaims(jwt.SigningMethodRS256,
			jwt.MapClaims{"sub": "member-1", "exp": time.Now().Add(time.Minute).Unix()})
		token.Header["kid"] = kid
		signed, err := token.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	oldToken := sign("old", oldKey)
	newToken := sign("new", newKey)
	verify := func(ks *KeyStore, token string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/sources", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		NewVerifier(ks).Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(w, req)
		return w.Code
	}
	if verify(store, oldToken) != http.StatusNoContent ||
		verify(store, newToken) != http.StatusUnauthorized {
		t.Fatal("gateway should trust only the initial JWKS key")
	}
	rotated.Store(true)
	if err := store.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	restartedStore := NewKeyStore(server.URL, time.Minute, logger)
	if err := restartedStore.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, ks := range []*KeyStore{store, restartedStore} {
		if verify(ks, oldToken) != http.StatusNoContent ||
			verify(ks, newToken) != http.StatusNoContent {
			t.Fatal("old and new tokens must survive JWKS refresh/restart overlap")
		}
	}
}

func TestPublicAuthProxyDoesNotForwardIdentityHeaders(t *testing.T) {
	handler := StripIdentityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-User-Id") != "" || r.Header.Get("X-User-Role") != "" {
			t.Error("public auth route forwarded caller-supplied identity")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	request.Header.Set("X-User-Id", "attacker")
	request.Header.Set("X-User-Role", "admin")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected sanitized request, got %d", response.Code)
	}
}

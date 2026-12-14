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
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func jwksServer(t *testing.T, kid *atomic.Value, failures int32) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) <= failures {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(jwksDocument{Keys: []jwk{{
			Kid: kid.Load().(string), Kty: "RSA", Alg: "RS256",
			N: base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func named(kid string) *atomic.Value {
	var value atomic.Value
	value.Store(kid)
	return &value
}

func quietStore(url string) *KeyStore {
	return NewKeyStore(url, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestKeyStoreRetriesSoonWhenAuthIsNotReady(t *testing.T) {
	server, _ := jwksServer(t, named("first"), 2)
	store := quietStore(server.URL)
	store.retryBase = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go store.Run(ctx)

	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, ok := store.get("first"); ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("keys not loaded; still waiting for the hourly refresh")
		}
	}
}

func TestUnknownKidReloadsTheKeysButNotOnEveryRequest(t *testing.T) {
	kid := named("old")
	server, requests := jwksServer(t, kid, 0)
	store := quietStore(server.URL)
	if err := store.refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	kid.Store("new")

	var wait sync.WaitGroup
	for range 20 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if _, ok := store.lookup(context.Background(), "new"); !ok {
				t.Error("rotated key not found")
			}
		}()
	}
	wait.Wait()
	for range 20 {
		store.lookup(context.Background(), "made-up")
	}

	if got := requests.Load(); got != 2 {
		t.Fatalf("JWKS requests = %d, want 2", got)
	}
}

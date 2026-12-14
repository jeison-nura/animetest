package authclient

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"mnglib/content/internal/app"
)

func TestCurrentRoleClientUsesInternalCredential(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/roles/check" || r.Method != http.MethodPost ||
			r.Header.Get("Authorization") != "Bearer internal-test-secret" {
			t.Errorf("unexpected authenticated role request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"allowed":true}`))
	}))
	defer server.Close()
	client, err := New(server.URL, "internal-test-secret", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := client.HasRole(t.Context(), "user-1", app.RolePublisher)
	if err != nil || !allowed {
		t.Fatalf("expected current role, got %v, %v", allowed, err)
	}
}

func TestCurrentRoleClientFailsClosed(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusServiceUnavailable} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		client, err := New(server.URL, "internal-test-secret", server.Client())
		if err != nil {
			t.Fatal(err)
		}
		allowed, err := client.HasRole(t.Context(), "user-1", app.RolePublisher)
		server.Close()
		if allowed || err == nil {
			t.Fatalf("status %d must deny role, got %v, %v", status, allowed, err)
		}
	}
	if _, err := New("http://auth:8081", "", http.DefaultClient); err == nil {
		t.Fatal("missing service credential must reject setup")
	}
}

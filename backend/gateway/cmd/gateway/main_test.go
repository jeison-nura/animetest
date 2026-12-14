package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProviderCreationRoutesThroughProtectedGatewayHandler(t *testing.T) {
	auth := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("provider mutation must not go to Auth")
	})
	protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/providers" {
			t.Fatalf("wrong path forwarded to Content: %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	router := newRouter(auth, protected)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/providers", nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("provider mutation was not routed through JWT protection: got %d", w.Code)
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/roles/check", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("internal role endpoint must not be public: got %d", w.Code)
	}
}

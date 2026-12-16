package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"mnglib/gateway/internal/config"
	"mnglib/gateway/internal/middleware"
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
	router := newRouter(auth, http.NotFoundHandler(), protected)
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

// Without CORS headers the browser hides the 429 and reports a network failure.
func TestRateLimitRejectionsAreReadableByTheWebApp(t *testing.T) {
	handler := wrap(slog.New(slog.NewTextHandler(io.Discard, nil)), middleware.NewRateLimiter(1, 1),
		config.Config{AllowedOrigin: "https://web.test", BodyLimitMB: 1},
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	var response *httptest.ResponseRecorder
	for range 2 {
		request := httptest.NewRequest(http.MethodGet, "/me/lists/anime", nil)
		request.Header.Set("Origin", "https://web.test")
		response = httptest.NewRecorder()
		handler.ServeHTTP(response, request)
	}

	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429", response.Code)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "https://web.test" {
		t.Errorf("Access-Control-Allow-Origin = %q", got)
	}
}

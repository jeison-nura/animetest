package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnlyCatalogReadsArePublic(t *testing.T) {
	status := func(code int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	router := newRouter(status(http.StatusTeapot), status(http.StatusOK), status(http.StatusUnauthorized))

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/catalog/trending", http.StatusOK},
		{http.MethodHead, "/catalog/entries/1", http.StatusOK},
		{http.MethodPost, "/catalog/entries", http.StatusUnauthorized},
		{http.MethodGet, "/me/continue-watching", http.StatusUnauthorized},
		{http.MethodGet, "/sources/1", http.StatusUnauthorized},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, w.Code, tc.want)
		}
	}
}

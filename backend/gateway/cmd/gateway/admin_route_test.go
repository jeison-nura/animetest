package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdminRoutesRequireAuthentication(t *testing.T) {
	reached := false
	router := newRouter(http.NotFoundHandler(), http.NotFoundHandler(), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		reached = true
	}))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/admin/sources", nil))
	if !reached {
		t.Fatal("/admin/ is not routed through the protected handler")
	}
}

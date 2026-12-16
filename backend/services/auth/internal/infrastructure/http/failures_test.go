package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mnglib/auth/internal/domain"
)

type failingSessions struct{ err error }

func (f failingSessions) Login(context.Context, string, string) (domain.TokenPair, error) {
	return domain.TokenPair{}, f.err
}
func (f failingSessions) Refresh(context.Context, string) (domain.TokenPair, error) {
	return domain.TokenPair{}, f.err
}
func (f failingSessions) Logout(context.Context, string) error { return f.err }

func TestBrowserStatusTellsOutagesApart(t *testing.T) {
	for name, tc := range map[string]struct {
		err          error
		path         string
		want         int
		clearsCookie bool
	}{
		"refresh outage":  {errors.New("db"), "refresh", http.StatusServiceUnavailable, false},
		"refresh invalid": {domain.ErrInvalidRefresh, "refresh", http.StatusUnauthorized, true},
		"refresh reuse":   {domain.ErrRefreshReuse, "refresh", http.StatusUnauthorized, true},
		"login outage":    {errors.New("db"), "login", http.StatusServiceUnavailable, false},
		"login wrong":     {domain.ErrInvalidCredentials, "login", http.StatusUnauthorized, false},
		"logout outage":   {errors.New("db"), "logout", http.StatusServiceUnavailable, false},
	} {
		t.Run(name, func(t *testing.T) {
			handler, err := NewBrowserHandler(failingSessions{tc.err}, BrowserConfig{WebOrigin: "https://web.test", RefreshTTL: time.Hour})
			if err != nil {
				t.Fatal(err)
			}
			request := browserRequest("/auth/browser/"+tc.path, "https://web.test", "api.test", `{"email":"a@b.io","password":"x"}`)
			request.AddCookie(&http.Cookie{Name: "__Host-mnglib_refresh", Value: "r"})
			recorder := httptest.NewRecorder()

			map[string]http.HandlerFunc{"refresh": handler.Refresh, "login": handler.Login, "logout": handler.Logout}[tc.path](recorder, request)

			if recorder.Code != tc.want {
				t.Errorf("status %d, want %d", recorder.Code, tc.want)
			}
			if cleared := len(recorder.Result().Cookies()) > 0; cleared != tc.clearsCookie {
				t.Errorf("cookie cleared = %v", cleared)
			}
		})
	}
}

func TestClientIPComesFromTheGatewayHeader(t *testing.T) {
	var got string
	handler := ClientIPMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = clientIP(r)
	}))
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.RemoteAddr = "172.18.0.9:5000"
	// X-Forwarded-For holds the proxy chain, so it never identifies the client.
	request.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if got != "172.18.0.9" {
		t.Errorf("without header: %q", got)
	}
	request.Header.Set("X-Client-IP", "203.0.113.50")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if got != "203.0.113.50" {
		t.Errorf("with header: %q", got)
	}
}

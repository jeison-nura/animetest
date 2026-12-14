package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mnglib/auth/internal/domain"
)

type fakeBrowserSessions struct {
	loginCalls int
	refreshArg string
	logoutArg  string
}

func (f *fakeBrowserSessions) Login(context.Context, string, string) (domain.TokenPair, error) {
	f.loginCalls++
	return domain.TokenPair{
		AccessToken: "access-only", RefreshToken: "private-refresh",
		TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Minute),
	}, nil
}
func (f *fakeBrowserSessions) Refresh(_ context.Context, token string) (domain.TokenPair, error) {
	f.refreshArg = token
	return domain.TokenPair{
		AccessToken: "new-access", RefreshToken: "rotated-refresh",
		TokenType: "Bearer", ExpiresAt: time.Now().Add(time.Minute),
	}, nil
}
func (f *fakeBrowserSessions) Logout(_ context.Context, token string) error {
	f.logoutArg = token
	return nil
}

func browserRequest(path, origin, host string, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Origin", origin)
	r.Host = host
	return r
}

func TestBrowserLoginSetsProtectedCookieWithoutExposingRefreshToken(t *testing.T) {
	sessions := &fakeBrowserSessions{}
	h, err := NewBrowserHandler(sessions, BrowserConfig{
		WebOrigin: "https://app.example.test", RefreshTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.Login(w, browserRequest("/auth/browser/login", "https://app.example.test",
		"api.example.test", `{"email":"member@example.test","password":"password"}`))
	result := w.Result()
	if result.StatusCode != http.StatusOK {
		t.Fatalf("login status %d: %s", result.StatusCode, w.Body.String())
	}
	cookies := result.Cookies()
	if len(cookies) != 1 || cookies[0].Name != "__Host-mnglib_refresh" ||
		cookies[0].Value != "private-refresh" || !cookies[0].HttpOnly ||
		!cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode ||
		cookies[0].Path != "/" || cookies[0].Domain != "" {
		t.Fatalf("missing host-only protected refresh cookie: %#v", cookies)
	}
	if strings.Contains(w.Body.String(), "private-refresh") ||
		strings.Contains(w.Body.String(), "refreshToken") ||
		!strings.Contains(w.Body.String(), `"accessToken":"access-only"`) {
		t.Fatal("browser response must contain access token but never refresh credential")
	}
}

func TestBrowserSessionsRejectMissingAndWrongOriginBeforeIssuingTokens(t *testing.T) {
	sessions := &fakeBrowserSessions{}
	h, err := NewBrowserHandler(sessions, BrowserConfig{
		WebOrigin: "https://app.example.test", RefreshTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"", "https://evil.example.test"} {
		w := httptest.NewRecorder()
		h.Login(w, browserRequest("/auth/browser/login", origin,
			"api.example.test", `{"email":"member@example.test","password":"password"}`))
		if w.Code != http.StatusForbidden || sessions.loginCalls != 0 || len(w.Result().Cookies()) != 0 {
			t.Fatalf("origin %q must not issue a session, got %d", origin, w.Code)
		}
	}
}

func TestBrowserRefreshRotatesCookieAndLogoutRevokesSession(t *testing.T) {
	sessions := &fakeBrowserSessions{}
	h, err := NewBrowserHandler(sessions, BrowserConfig{
		WebOrigin: "https://app.example.test", RefreshTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	refresh := browserRequest("/auth/browser/refresh", "https://app.example.test", "api.example.test", "")
	refresh.AddCookie(&http.Cookie{Name: "__Host-mnglib_refresh", Value: "first-refresh"})
	w := httptest.NewRecorder()
	h.Refresh(w, refresh)
	if w.Code != http.StatusOK || sessions.refreshArg != "first-refresh" ||
		len(w.Result().Cookies()) != 1 || w.Result().Cookies()[0].Value != "rotated-refresh" ||
		strings.Contains(w.Body.String(), "rotated-refresh") {
		t.Fatalf("refresh should rotate only the cookie; status=%d body=%s", w.Code, w.Body.String())
	}
	logout := browserRequest("/auth/browser/logout", "https://app.example.test", "api.example.test", "")
	logout.AddCookie(&http.Cookie{Name: "__Host-mnglib_refresh", Value: "rotated-refresh"})
	w = httptest.NewRecorder()
	h.Logout(w, logout)
	if w.Code != http.StatusNoContent || sessions.logoutArg != "rotated-refresh" ||
		len(w.Result().Cookies()) != 1 || w.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatalf("logout must revoke and expire cookie; status=%d", w.Code)
	}
}

func TestInsecureDevCookiesAreExplicitAndLocalhostOnly(t *testing.T) {
	for _, origin := range []string{"http://app.example.test", "http://127.0.0.1:3000"} {
		_, err := NewBrowserHandler(&fakeBrowserSessions{}, BrowserConfig{
			WebOrigin: origin, RefreshTTL: time.Hour,
		})
		if err == nil {
			t.Fatalf("production must reject HTTP origin %s", origin)
		}
	}
	if _, err := NewBrowserHandler(&fakeBrowserSessions{}, BrowserConfig{
		WebOrigin: "http://evil.example.test", RefreshTTL: time.Hour, InsecureLocalhost: true,
	}); err == nil {
		t.Fatal("development HTTP mode must not allow remote origins")
	}
	sessions := &fakeBrowserSessions{}
	h, err := NewBrowserHandler(sessions, BrowserConfig{
		WebOrigin: "http://localhost:3000", RefreshTTL: time.Hour, InsecureLocalhost: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.Login(w, browserRequest("/auth/browser/login", "http://localhost:3000",
		"localhost:8080", `{"email":"member@example.test","password":"password"}`))
	if w.Code != http.StatusOK || len(w.Result().Cookies()) != 1 ||
		w.Result().Cookies()[0].Secure || w.Result().Cookies()[0].Name != "mnglib_refresh_dev" {
		t.Fatalf("localhost mode should use distinct non-Secure cookie, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.Login(w, browserRequest("/auth/browser/login", "http://localhost:3000",
		"remote.example.test", `{"email":"member@example.test","password":"password"}`))
	if w.Code != http.StatusForbidden {
		t.Fatal("localhost cookie mode must reject non-local API host")
	}
}

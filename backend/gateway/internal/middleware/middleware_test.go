package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimit_AllowsWithinLimit(t *testing.T) {
	rl := NewRateLimiter(1, 10)
	handler := RateLimit(rl, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 10; i++ {
		req := httptest.NewRequest("GET", "/test", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("request %d: expected 200, got %d", i, rec.Code)
		}
	}
}

func TestRateLimit_BlocksAfterLimit(t *testing.T) {
	rl := NewRateLimiter(1, 3)
	handler := RateLimit(rl, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Exhaust limit
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest("GET", "/test", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d should succeed", i)
		}
	}

	// Next request should be blocked
	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 after limit, got %d", rec.Code)
	}
}

func TestRateLimit_BurstAndRefillAreSeparate(t *testing.T) {
	limiter := NewRateLimiter(10, 3)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	now := start
	limiter.now = func() time.Time { return now }
	allowed := func() (count int) {
		for limiter.allow("ip") {
			count++
		}
		return count
	}

	if got := allowed(); got != 3 {
		t.Fatalf("burst = %d, want 3", got)
	}
	now = now.Add(200 * time.Millisecond) // 10 per second: two tokens back
	if got := allowed(); got != 2 {
		t.Fatalf("after 200ms = %d, want 2", got)
	}
	now = now.Add(time.Hour)
	if got := allowed(); got != 3 {
		t.Fatalf("after a long pause = %d, want the burst of 3", got)
	}
}

func TestRateLimit_TrustedProxyUsesXFF(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	handler := RateLimit(rl, []string{"10.0.0.1"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Request from trusted proxy with X-Forwarded-For - uses forwarded IP
	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("trusted proxy with XFF: expected 200, got %d", rec.Code)
	}

	// A different client through the same overwriting proxy has its own budget.
	req2 := httptest.NewRequest("GET", "/test", nil)
	req2.RemoteAddr = "10.0.0.1:12345"
	req2.Header.Set("X-Forwarded-For", "203.0.113.51")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Errorf("trusted proxy different XFF: expected 200, got %d", rec2.Code)
	}
}

func TestRateLimit_ReconnectDoesNotResetClientBudget(t *testing.T) {
	handler := RateLimit(NewRateLimiter(1, 1), nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i, addr := range []string{"192.0.2.8:12345", "192.0.2.8:54321"} {
		req := httptest.NewRequest("GET", "/test", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		expected := http.StatusOK
		if i > 0 {
			expected = http.StatusTooManyRequests
		}
		if rec.Code != expected {
			t.Fatalf("request %d from %s: expected %d, got %d", i, addr, expected, rec.Code)
		}
	}
}

func TestRateLimit_UntrustedHeaderAndPortCannotResetBudget(t *testing.T) {
	handler := RateLimit(NewRateLimiter(1, 1), []string{"10.0.0.1"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i, addr := range []string{"192.0.2.8:12345", "192.0.2.8:54321"} {
		req := httptest.NewRequest("GET", "/test", nil)
		req.RemoteAddr = addr
		req.Header.Set("X-Forwarded-For", []string{"203.0.113.1", "203.0.113.2"}[i])
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		expected := http.StatusOK
		if i > 0 {
			expected = http.StatusTooManyRequests
		}
		if rec.Code != expected {
			t.Fatalf("untrusted request %d: expected %d, got %d", i, expected, rec.Code)
		}
	}
}

func TestRateLimit_TrustedProxyIgnoresUnverifiedForwardedPrefix(t *testing.T) {
	handler := RateLimit(NewRateLimiter(1, 1), []string{"10.0.0.1"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i, forwarded := range []string{"203.0.113.1, 192.0.2.8", "203.0.113.2, 192.0.2.8"} {
		req := httptest.NewRequest("GET", "/test", nil)
		req.RemoteAddr = "10.0.0.1:12345"
		req.Header.Set("X-Forwarded-For", forwarded)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		expected := http.StatusOK
		if i > 0 {
			expected = http.StatusTooManyRequests
		}
		if rec.Code != expected {
			t.Fatalf("forwarded request %d: expected %d, got %d", i, expected, rec.Code)
		}
	}
}

func TestRateLimit_UntrustedProxyUsesRemoteAddr(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	handler := RateLimit(rl, []string{"10.0.0.1"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Request from non-trusted IP with X-Forwarded-For - uses RemoteAddr, not XFF
	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.100:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("untrusted proxy: expected 200, got %d", rec.Code)
	}

	// Second request from same RemoteAddr but different XFF - blocked (same key = RemoteAddr)
	req2 := httptest.NewRequest("GET", "/test", nil)
	req2.RemoteAddr = "192.168.1.100:12345"
	req2.Header.Set("X-Forwarded-For", "203.0.113.51")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Errorf("untrusted proxy same RemoteAddr: expected 429, got %d", rec2.Code)
	}
}

func TestBodyLimit_PassesSmallBody(t *testing.T) {
	handler := BodyLimit(1024, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("POST", "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestRateLimit_ForwardsResolvedClientIPOverClientValue(t *testing.T) {
	cases := []struct {
		name, peer, xff, want string
		trusted               []string
	}{
		{"behind trusted proxy", "172.30.250.2:5000", "203.0.113.50", "203.0.113.50", []string{"172.30.250.2"}},
		{"direct client", "198.51.100.7:5000", "203.0.113.50", "198.51.100.7", nil},
	}
	for _, tc := range cases {
		var got []string
		handler := RateLimit(NewRateLimiter(10, 10), tc.trusted, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			got = r.Header.Values("X-Client-IP")
		}))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set("X-Forwarded-For", tc.xff)
		req.Header.Set("X-Client-IP", "6.6.6.6")
		handler.ServeHTTP(httptest.NewRecorder(), req)
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("%s: X-Client-IP = %v, want [%s]", tc.name, got, tc.want)
		}
	}
}

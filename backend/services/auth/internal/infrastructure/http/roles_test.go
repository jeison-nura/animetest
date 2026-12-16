package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mnglib/auth/internal/domain"
)

type fakeRoleChecker struct {
	allowed bool
	err     error
	calls   int
}

func (f *fakeRoleChecker) HasRole(context.Context, string, domain.Role) (bool, error) {
	f.calls++
	return f.allowed, f.err
}

func roleHTTPTestRequest(token string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/internal/roles/check",
		strings.NewReader(`{"userId":"user-1","role":"publisher"}`))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return request
}

func TestRoleEndpointRequiresServiceCredential(t *testing.T) {
	checker := &fakeRoleChecker{allowed: true}
	handler := NewRoleHandler(checker, "secret-for-test")
	for _, token := range []string{"", "wrong"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, roleHTTPTestRequest(token))
		if response.Code != http.StatusUnauthorized || checker.calls != 0 {
			t.Fatalf("invalid service token must not read roles: %d, %d", response.Code, checker.calls)
		}
	}
}

func TestRoleEndpointReturnsCurrentRoleDecision(t *testing.T) {
	checker := &fakeRoleChecker{allowed: true}
	handler := NewRoleHandler(checker, "secret-for-test")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, roleHTTPTestRequest("secret-for-test"))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"allowed":true`) {
		t.Fatalf("expected role allowed, got %d %s", response.Code, response.Body.String())
	}
	checker.allowed = false
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, roleHTTPTestRequest("secret-for-test"))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"allowed":false`) {
		t.Fatalf("expected revocation denied, got %d %s", response.Code, response.Body.String())
	}
}

func TestRoleEndpointFailsClosedOnLookupError(t *testing.T) {
	checker := &fakeRoleChecker{allowed: true, err: errors.New("database unavailable")}
	response := httptest.NewRecorder()
	NewRoleHandler(checker, "secret-for-test").ServeHTTP(response, roleHTTPTestRequest("secret-for-test"))
	if response.Code != http.StatusServiceUnavailable ||
		strings.Contains(response.Body.String(), "database unavailable") ||
		strings.Contains(response.Body.String(), `"allowed":true`) {
		t.Fatalf("lookup failure must be safe, got %d %s", response.Code, response.Body.String())
	}
}

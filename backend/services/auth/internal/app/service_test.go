package app

import (
	"errors"
	"testing"

	"mnglib/auth/internal/domain"
)

func TestRegister_Success(t *testing.T) {
	users := &mockUserRepo{}
	svc := newTestService(users, &mockRefreshRepo{}, &mockHasher{}, &mockIssuer{})

	public, err := svc.Register(t.Context(), "Test@Example.com", "testuser", "secret123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if public.Email != "test@example.com" {
		t.Errorf("expected normalized email, got %q", public.Email)
	}
}

func TestRegister_EmailTaken(t *testing.T) {
	users := &mockUserRepo{createErr: domain.ErrEmailTaken}
	svc := newTestService(users, &mockRefreshRepo{}, &mockHasher{}, &mockIssuer{})

	_, err := svc.Register(t.Context(), "test@example.com", "testuser", "secret123")
	if err != domain.ErrEmailTaken {
		t.Errorf("expected ErrEmailTaken, got %v", err)
	}
}

func TestLogin_Success(t *testing.T) {
	user := readyUser("user-1")
	hasher := &mockHasher{verify: true}
	users := &mockUserRepo{getByEmailResult: user}
	svc := newTestService(users, &mockRefreshRepo{}, hasher, &mockIssuer{})

	pair, err := svc.Login(t.Context(), "test@example.com", "secret123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pair.AccessToken != "access-token" {
		t.Errorf("expected access token, got %q", pair.AccessToken)
	}
	if pair.RefreshToken == "" {
		t.Error("expected non-empty refresh token")
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	user := readyUser("user-1")
	hasher := &mockHasher{verify: false}
	users := &mockUserRepo{getByEmailResult: user}
	svc := newTestService(users, &mockRefreshRepo{}, hasher, &mockIssuer{})

	_, err := svc.Login(t.Context(), "test@example.com", "wrong-password")
	if err != domain.ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestLogin_UserNotFound(t *testing.T) {
	svc := newTestService(&mockUserRepo{}, &mockRefreshRepo{}, &mockHasher{}, &mockIssuer{})

	_, err := svc.Login(t.Context(), "unknown@example.com", "password")
	if err != domain.ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials for unknown user, got %v", err)
	}
}

func TestLogout_Success(t *testing.T) {
	refresh := &mockRefreshRepo{findResult: &RefreshToken{ID: "token-1"}}
	svc := newTestService(&mockUserRepo{}, refresh, &mockHasher{}, &mockIssuer{})

	if err := svc.Logout(t.Context(), "refresh-token"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRefresh_ReuseRevokesAllSessions(t *testing.T) {
	refresh := &mockRefreshRepo{
		findResult: &RefreshToken{ID: "token-1", UserID: "user-1"},
		findErr:    domain.ErrRefreshReuse,
	}
	svc := newTestService(&mockUserRepo{}, refresh, &mockHasher{}, &mockIssuer{})

	_, err := svc.Refresh(t.Context(), "stale-refresh-token")
	if !errors.Is(err, domain.ErrRefreshReuse) {
		t.Errorf("expected ErrRefreshReuse, got %v", err)
	}
	if !refresh.revokeAll {
		t.Error("expected RevokeAllForUser to be called on refresh reuse")
	}
	tx, ok := refresh.lastTx.(*mockTx)
	if !ok || !tx.committed {
		t.Error("expected reuse revocation to be committed before returning")
	}
}

func TestRefresh_UnknownTokenDoesNotRevokeSessions(t *testing.T) {
	refresh := &mockRefreshRepo{findErr: domain.ErrInvalidRefresh}
	svc := newTestService(&mockUserRepo{}, refresh, &mockHasher{}, &mockIssuer{})

	_, err := svc.Refresh(t.Context(), "unknown-refresh-token")
	if !errors.Is(err, domain.ErrInvalidRefresh) {
		t.Fatalf("expected ErrInvalidRefresh, got %v", err)
	}
	if refresh.revokeAll {
		t.Error("unknown token must not revoke another user's sessions")
	}
	if tx, ok := refresh.lastTx.(*mockTx); !ok || tx.committed {
		t.Error("unknown token must not commit a revocation")
	}
}

func TestRefresh_AtomicTransaction(t *testing.T) {
	refresh := &mockRefreshRepo{
		findResult: &RefreshToken{ID: "token-1", UserID: "user-1"},
	}
	svc := newTestService(&mockUserRepo{}, refresh, &mockHasher{}, &mockIssuer{})

	pair, err := svc.Refresh(t.Context(), "valid-refresh-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !refresh.beganTx {
		t.Error("expected BeginTx to be called")
	}
	mtx, ok := refresh.lastTx.(*mockTx)
	if !ok {
		t.Fatalf("expected lastTx to be *mockTx, got %T", refresh.lastTx)
	}
	if !mtx.committed {
		t.Error("expected transaction to be committed")
	}
	if pair.AccessToken != "access-token" {
		t.Errorf("expected access token, got %q", pair.AccessToken)
	}
}

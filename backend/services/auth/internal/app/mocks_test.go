package app

import (
	"context"
	"io"
	"log/slog"
	"time"

	"mnglib/auth/internal/domain"
)

type mockUserRepo struct {
	getByEmailResult *domain.User
	getByEmailErr    error
	getByIDResult    *domain.User
	createErr        error
	getByIDErr       error
}

func (m *mockUserRepo) Create(ctx context.Context, user *domain.User) error { return m.createErr }
func (m *mockUserRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	return m.getByEmailResult, m.getByEmailErr
}
func (m *mockUserRepo) GetByID(ctx context.Context, id string) (*domain.User, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}
	if m.getByIDResult != nil {
		return m.getByIDResult, nil
	}
	return &domain.User{ID: id, Email: "test@example.com", Username: "testuser"}, nil
}

type mockRefreshRepo struct {
	findResult *RefreshToken
	findErr    error
	revokeAll  bool
	beganTx    bool
	lastTx     Tx
	revokeErr  error
}

func (m *mockRefreshRepo) Create(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	return nil
}
func (m *mockRefreshRepo) FindActive(ctx context.Context, tokenHash string) (*RefreshToken, error) {
	return m.findResult, m.findErr
}
func (m *mockRefreshRepo) Revoke(ctx context.Context, tokenID string) error { return m.revokeErr }
func (m *mockRefreshRepo) RevokeAllForUser(ctx context.Context, userID string) error {
	m.revokeAll = true
	return nil
}
func (m *mockRefreshRepo) BeginTx(ctx context.Context) (Tx, error) {
	m.beganTx = true
	m.lastTx = &mockTx{}
	return m.lastTx, nil
}
func (m *mockRefreshRepo) WithTx(tx Tx) RefreshRepo {
	return m
}

type mockTx struct {
	committed bool
}

func (m *mockTx) Commit(ctx context.Context) error { m.committed = true; return nil }
func (m *mockTx) Rollback(ctx context.Context)     {}

func (m *mockUserRepo) WithTx(tx Tx) UserRepo {
	return m
}

type mockHasher struct {
	verify bool
	err    error
}

func (m *mockHasher) Hash(context.Context, string) (string, error) { return "hashed-password", m.err }
func (m *mockHasher) Verify(context.Context, string, string) (bool, error) {
	return m.verify, m.err
}

type mockIssuer struct{}

func (m *mockIssuer) Issue(ctx context.Context, claims domain.AccessTokenClaims) (string, time.Time, error) {
	return "access-token", time.Now().Add(time.Minute), nil
}
func (m *mockIssuer) JWKSJSON() []byte { return []byte(`{"keys":[]}`) }

func newTestService(users UserRepo, refresh RefreshRepo, hasher Hasher, issuer TokenIssuer) *Service {
	return NewService(users, refresh, hasher, issuer, 15*time.Minute, 720*time.Hour)
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func readyUser(id string) *domain.User {
	return &domain.User{ID: id, Email: "test@example.com", Username: "testuser"}
}

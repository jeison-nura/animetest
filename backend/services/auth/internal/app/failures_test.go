package app

import (
	"errors"
	"testing"

	"mnglib/auth/internal/domain"
)

var errDatabase = errors.New("database down")

// An outage must not look like a bad password or a dead session.
func TestStorageFailuresAreNotReportedAsBadCredentials(t *testing.T) {
	token := &RefreshToken{ID: "t", UserID: "u"}
	for name, call := range map[string]func() error{
		"login": func() error {
			svc := newTestService(&mockUserRepo{getByEmailErr: errDatabase}, &mockRefreshRepo{}, &mockHasher{}, &mockIssuer{})
			_, err := svc.Login(t.Context(), "a@b.io", "secret123")
			return err
		},
		"refresh lookup": func() error {
			svc := newTestService(&mockUserRepo{}, &mockRefreshRepo{findErr: errDatabase}, &mockHasher{}, &mockIssuer{})
			_, err := svc.Refresh(t.Context(), "r")
			return err
		},
		"refresh user": func() error {
			svc := newTestService(&mockUserRepo{getByIDErr: errDatabase}, &mockRefreshRepo{findResult: token}, &mockHasher{}, &mockIssuer{})
			_, err := svc.Refresh(t.Context(), "r")
			return err
		},
		"logout lookup": func() error {
			svc := newTestService(&mockUserRepo{}, &mockRefreshRepo{findErr: errDatabase}, &mockHasher{}, &mockIssuer{})
			return svc.Logout(t.Context(), "r")
		},
	} {
		if err := call(); !errors.Is(err, errDatabase) {
			t.Errorf("%s: error = %v, want the storage error", name, err)
		}
	}
}

func TestLogoutOfAnUnknownSessionSucceeds(t *testing.T) {
	svc := newTestService(&mockUserRepo{}, &mockRefreshRepo{findErr: domain.ErrInvalidRefresh}, &mockHasher{}, &mockIssuer{})
	if err := svc.Logout(t.Context(), "r"); err != nil {
		t.Fatal(err)
	}
}

func TestOutagesDoNotCountAsFailedLogins(t *testing.T) {
	users := &mockUserRepo{getByEmailErr: errDatabase}
	svc := newTestService(users, &mockRefreshRepo{}, &mockHasher{verify: true}, &mockIssuer{})
	for i := 0; i < maxLoginFailures*2; i++ {
		svc.Login(t.Context(), "a@b.io", "secret123")
	}
	users.getByEmailErr, users.getByEmailResult = nil, readyUser("u")

	if _, err := svc.Login(t.Context(), "a@b.io", "secret123"); err != nil {
		t.Fatal(err)
	}
}

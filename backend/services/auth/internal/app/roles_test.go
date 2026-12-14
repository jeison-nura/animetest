package app

import (
	"context"
	"testing"

	"mnglib/auth/internal/domain"
)

type fakeRoleWriter struct {
	grants  int
	revokes int
}

type fakeRoleReader struct {
	roles []domain.Role
	err   error
}

func (f *fakeRoleReader) ListForUser(context.Context, string) ([]domain.Role, error) {
	return f.roles, f.err
}

func TestCurrentRoleCheckUsesPersistedRoles(t *testing.T) {
	reader := &fakeRoleReader{roles: []domain.Role{domain.RolePublisher}}
	checker := NewRoleChecker(reader)
	allowed, err := checker.HasRole(t.Context(), "user-1", domain.RolePublisher)
	if err != nil || !allowed {
		t.Fatalf("expected current publisher allowed, got %v, %v", allowed, err)
	}
	reader.roles = nil
	allowed, err = checker.HasRole(t.Context(), "user-1", domain.RolePublisher)
	if err != nil || allowed {
		t.Fatalf("revocation must deny the next check, got %v, %v", allowed, err)
	}
}

func TestCurrentRoleCheckFailsClosed(t *testing.T) {
	reader := &fakeRoleReader{err: context.DeadlineExceeded}
	checker := NewRoleChecker(reader)
	if allowed, err := checker.HasRole(t.Context(), "user-1", domain.RoleAdmin); allowed || err == nil {
		t.Fatalf("lookup error must not allow role, got %v, %v", allowed, err)
	}
}

func (f *fakeRoleWriter) Grant(context.Context, string, domain.Role, string) error {
	f.grants++
	return nil
}
func (f *fakeRoleWriter) Revoke(context.Context, string, domain.Role, string) error {
	f.revokes++
	return nil
}

func TestRoleAdministrationRejectsInvalidOperatorAndRole(t *testing.T) {
	for _, tc := range []struct {
		name, user, operator string
		role                 domain.Role
	}{
		{"missing operator", "user-id", "", domain.RoleAdmin},
		{"blank operator", "user-id", "   ", domain.RolePublisher},
		{"missing user", "", "operator:alice", domain.RolePublisher},
		{"implicit member", "user-id", "operator:alice", "member"},
		{"unknown role", "user-id", "operator:alice", "superuser"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &fakeRoleWriter{}
			admin := NewRoleAdministration(writer)
			if err := admin.Grant(t.Context(), tc.user, tc.role, tc.operator); err == nil {
				t.Fatal("grant should fail before storage for invalid input")
			}
			if err := admin.Revoke(t.Context(), tc.user, tc.role, tc.operator); err == nil {
				t.Fatal("revoke should fail before storage for invalid input")
			}
			if writer.grants != 0 || writer.revokes != 0 {
				t.Fatal("invalid input must never reach role storage")
			}
		})
	}
}

func TestRoleAdministrationAllowsElevatedRoles(t *testing.T) {
	writer := &fakeRoleWriter{}
	admin := NewRoleAdministration(writer)
	if err := admin.Grant(t.Context(), "user-id", domain.RolePublisher, "operator:alice"); err != nil {
		t.Fatal(err)
	}
	if err := admin.Revoke(t.Context(), "user-id", domain.RoleAdmin, "operator:alice"); err != nil {
		t.Fatal(err)
	}
	if writer.grants != 1 || writer.revokes != 1 {
		t.Fatalf("expected authorized role operations, got %d grants and %d revokes", writer.grants, writer.revokes)
	}
}

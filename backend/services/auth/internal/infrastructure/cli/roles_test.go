package cli

import (
	"context"
	"testing"

	"mnglib/auth/internal/domain"
)

type fakeRoleCommand struct {
	grants, revokes int
}

func (f *fakeRoleCommand) Grant(context.Context, string, domain.Role, string) error {
	f.grants++
	return nil
}
func (f *fakeRoleCommand) Revoke(context.Context, string, domain.Role, string) error {
	f.revokes++
	return nil
}

func TestRoleCommandRejectsMissingOrInvalidArguments(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"list", "--user-id", "user-1", "--role", "admin", "--operator-id", "ops:alice"},
		{"grant", "--role", "admin", "--operator-id", "ops:alice"},
		{"grant", "--user-id", "user-1", "--role", "admin"},
		{"grant", "--user-id", "user-1", "--role", "member", "--operator-id", "ops:alice"},
	} {
		command := &fakeRoleCommand{}
		if err := Run(t.Context(), args, command); err == nil {
			t.Fatalf("expected error for %v", args)
		}
		if command.grants != 0 || command.revokes != 0 {
			t.Fatalf("invalid arguments reached role mutation: %v", args)
		}
	}
}

func TestRoleCommandRoutesGrantAndRevoke(t *testing.T) {
	command := &fakeRoleCommand{}
	for _, action := range []string{"grant", "revoke"} {
		if err := Run(t.Context(), []string{
			action, "--user-id", "user-1", "--role", "publisher", "--operator-id", "ops:alice",
		}, command); err != nil {
			t.Fatal(err)
		}
	}
	if command.grants != 1 || command.revokes != 1 {
		t.Fatalf("expected one grant and revoke, got %d and %d", command.grants, command.revokes)
	}
}

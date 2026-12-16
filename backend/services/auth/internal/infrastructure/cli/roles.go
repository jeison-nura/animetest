package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"mnglib/auth/internal/domain"
)

type RoleCommand interface {
	Grant(ctx context.Context, userID string, role domain.Role, operatorID string) error
	Revoke(ctx context.Context, userID string, role domain.Role, operatorID string) error
}

func Run(ctx context.Context, args []string, command RoleCommand) error {
	if len(args) == 0 || (args[0] != "grant" && args[0] != "revoke") {
		return errors.New("usage: roles grant|revoke --user-id UUID --role publisher|admin --operator-id ID")
	}
	flags := flag.NewFlagSet("roles "+args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	userID := flags.String("user-id", "", "target user UUID")
	role := flags.String("role", "", "publisher or admin")
	operatorID := flags.String("operator-id", "", "trusted operator identifier")
	if err := flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("parse role change: %w", err)
	}
	if flags.NArg() != 0 || strings.TrimSpace(*userID) == "" ||
		strings.TrimSpace(*operatorID) == "" ||
		(*role != string(domain.RolePublisher) && *role != string(domain.RoleAdmin)) {
		return errors.New("role change requires a target user, elevated role and operator identifier")
	}
	if args[0] == "grant" {
		return command.Grant(ctx, *userID, domain.Role(*role), *operatorID)
	}
	return command.Revoke(ctx, *userID, domain.Role(*role), *operatorID)
}

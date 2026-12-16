package app

import (
	"context"
	"errors"
	"strings"

	"mnglib/auth/internal/domain"
)

// RoleReader returns current persisted privileges, never a JWT snapshot.
type RoleReader interface {
	ListForUser(ctx context.Context, userID string) ([]domain.Role, error)
}

type RoleChecker struct {
	reader RoleReader
}

func NewRoleChecker(reader RoleReader) *RoleChecker {
	return &RoleChecker{reader: reader}
}

func (c *RoleChecker) HasRole(ctx context.Context, userID string, expected domain.Role) (bool, error) {
	if strings.TrimSpace(userID) == "" ||
		(expected != domain.RolePublisher && expected != domain.RoleAdmin) {
		return false, ErrInvalidRoleChange
	}
	roles, err := c.reader.ListForUser(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, role := range roles {
		if role == expected {
			return true, nil
		}
	}
	return false, nil
}

type RoleWriter interface {
	Grant(ctx context.Context, userID string, role domain.Role, operatorID string) error
	Revoke(ctx context.Context, userID string, role domain.Role, operatorID string) error
}

var ErrInvalidRoleChange = errors.New("role change requires a user, an operator and an elevated role")

type RoleAdministration struct {
	writer RoleWriter
}

func NewRoleAdministration(writer RoleWriter) *RoleAdministration {
	return &RoleAdministration{writer: writer}
}

func (a *RoleAdministration) Grant(ctx context.Context, userID string, role domain.Role, operatorID string) error {
	if !validRoleChange(userID, role, operatorID) {
		return ErrInvalidRoleChange
	}
	return a.writer.Grant(ctx, userID, role, operatorID)
}

func (a *RoleAdministration) Revoke(ctx context.Context, userID string, role domain.Role, operatorID string) error {
	if !validRoleChange(userID, role, operatorID) {
		return ErrInvalidRoleChange
	}
	return a.writer.Revoke(ctx, userID, role, operatorID)
}

func validRoleChange(userID string, role domain.Role, operatorID string) bool {
	return strings.TrimSpace(userID) != "" &&
		strings.TrimSpace(operatorID) != "" &&
		(role == domain.RolePublisher || role == domain.RoleAdmin)
}

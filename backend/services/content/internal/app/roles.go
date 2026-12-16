package app

import "context"

type Role string

const (
	RolePublisher Role = "publisher"
	RoleAdmin     Role = "admin"
)

// RoleAuthorizer checks the authoritative Auth database for each privileged
// action. A forwarded header or access-token snapshot is not sufficient.
type RoleAuthorizer interface {
	HasRole(ctx context.Context, userID string, role Role) (bool, error)
}

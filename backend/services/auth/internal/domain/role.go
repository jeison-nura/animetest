package domain

// Member is the implicit role of every registered user. Only elevated roles
// are stored and can be granted by an operator.
type Role string

const (
	RolePublisher Role = "publisher"
	RoleAdmin     Role = "admin"
)

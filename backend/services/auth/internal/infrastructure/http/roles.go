package http

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"mnglib/auth/internal/domain"
)

type RoleChecker interface {
	HasRole(ctx context.Context, userID string, role domain.Role) (bool, error)
}

type roleRequest struct {
	UserID string      `json:"userId"`
	Role   domain.Role `json:"role"`
}

// NewRoleHandler is only mounted on /internal/, never under the gateway's
// publicly proxied /auth/ prefix. The secret is injected at deployment.
func NewRoleHandler(checker RoleChecker, secret string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if secret == "" || token == "" ||
			subtle.ConstantTimeCompare([]byte(token), []byte(secret)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var request roleRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil ||
			decoder.Decode(new(any)) != io.EOF ||
			strings.TrimSpace(request.UserID) == "" ||
			(request.Role != domain.RolePublisher && request.Role != domain.RoleAdmin) {
			http.Error(w, "invalid role check", http.StatusBadRequest)
			return
		}
		allowed, err := checker.HasRole(r.Context(), request.UserID, request.Role)
		if err != nil {
			http.Error(w, "role lookup unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Allowed bool `json:"allowed"`
		}{Allowed: allowed})
	})
}

package authmw

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Profile answers GET /me/profile from the claims the gateway already verified.
func Profile(w http.ResponseWriter, r *http.Request) {
	identity, ok := FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing identity")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"id":       identity.UserID,
		"email":    identity.Email,
		"username": identity.Username,
		"handle":   strings.ToLower(identity.Username),
	})
}

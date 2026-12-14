package authmw

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProfileReturnsTheVerifiedIdentity(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/me/profile", nil)
	request = request.WithContext(context.WithValue(request.Context(), identityContextKey{},
		Identity{UserID: "u-1", Email: "a@b.io", Username: "AnimeSenpai"}))
	response := httptest.NewRecorder()

	Profile(response, request)

	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"id": "u-1", "email": "a@b.io", "username": "AnimeSenpai", "handle": "animesenpai",
	} {
		if body[key] != want {
			t.Errorf("%s = %q, want %q", key, body[key], want)
		}
	}
}

func TestProfileWithoutIdentityIsUnauthorized(t *testing.T) {
	response := httptest.NewRecorder()
	Profile(response, httptest.NewRequest(http.MethodGet, "/me/profile", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", response.Code)
	}
}

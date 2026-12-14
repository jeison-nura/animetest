package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNotificationsAreListedForTheCaller(t *testing.T) {
	router := WithUserID(NewRouter(NewHandler(&mockRepo{}, time.Now)))
	request := httptest.NewRequest(http.MethodGet, "/me/notifications", nil)
	request.Header.Set("X-User-Id", "u1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	want := `[{"catalogId":7,"kind":"episode","number":3,"createdAt":"2026-01-02T00:00:00Z"}]`
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != want {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
}

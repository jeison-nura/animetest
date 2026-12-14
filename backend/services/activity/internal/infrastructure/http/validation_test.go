package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWritesValidateTheirInput(t *testing.T) {
	handler := WithUserID(NewRouter(NewHandler(&mockRepo{}, time.Now)))
	long := strings.Repeat("x", 101)
	const bad = http.StatusUnprocessableEntity
	for name, tc := range map[string]struct {
		method, path, body string
		want               int
	}{
		"list ok":           {"POST", "/me/lists", `{"catalogId":1,"kind":"anime","status":"planned"}`, 204},
		"list bad kind":     {"POST", "/me/lists", `{"catalogId":1,"kind":"movie","status":"completed"}`, bad},
		"list bad status":   {"POST", "/me/lists", `{"catalogId":1,"kind":"anime","status":"done"}`, bad},
		"list extra field":  {"POST", "/me/lists", `{"catalogId":1,"kind":"anime","status":"completed","userId":"x"}`, bad},
		"progress ok":       {"POST", "/me/progress", `{"catalogId":1,"episode":"Ep 1","progress":100,"provider":"x"}`, 204},
		"progress negative": {"POST", "/me/progress", `{"catalogId":1,"progress":-1}`, bad},
		"progress over 100": {"POST", "/me/progress", `{"catalogId":1,"progress":101}`, bad},
		"long episode":      {"POST", "/me/progress", `{"catalogId":1,"episode":"` + long + `"}`, bad},
		"settings ok":       {"PUT", "/me/settings", `{"displayName":"A","email":"","language":"English","country":""}`, 204},
		"long name":         {"PUT", "/me/settings", `{"displayName":"` + long + `"}`, bad},
		"huge body":         {"PUT", "/me/settings", `{"country":"` + strings.Repeat("a", 20<<10) + `"}`, bad},
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("X-User-Id", "u")
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != tc.want {
				t.Errorf("status %d, want %d: %s", recorder.Code, tc.want, recorder.Body)
			}
		})
	}
}

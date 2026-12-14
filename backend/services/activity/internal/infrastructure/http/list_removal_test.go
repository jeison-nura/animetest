package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRemovingFromTheList(t *testing.T) {
	for path, want := range map[string]int{
		"/me/lists/7":   http.StatusNoContent,
		"/me/lists/0":   http.StatusUnprocessableEntity,
		"/me/lists/abc": http.StatusUnprocessableEntity,
	} {
		repo := &mockRepo{}
		request := httptest.NewRequest(http.MethodDelete, path, nil)
		request.Header.Set("X-User-Id", "u1")
		response := httptest.NewRecorder()
		WithUserID(NewRouter(NewHandler(repo, time.Now))).ServeHTTP(response, request)

		if response.Code != want {
			t.Errorf("%s = %d, want %d", path, response.Code, want)
		}
		if removed := want == http.StatusNoContent; removed != (repo.removed == "u1:7") {
			t.Errorf("%s removed %q", path, repo.removed)
		}
	}
}

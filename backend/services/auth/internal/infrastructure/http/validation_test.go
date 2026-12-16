package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterValidatesItsInput(t *testing.T) {
	handler := NewRouter(NewHandler(&stubAuthService{}))
	ok := `{"email":"a@b.io","username":"anime_1","password":"secret123"}`
	long := strings.Repeat("x", 129)
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"valid":                {ok, http.StatusCreated},
		"email without domain": {strings.Replace(ok, "a@b.io", "a@b", 1), http.StatusUnprocessableEntity},
		"email with space":     {strings.Replace(ok, "a@b.io", "a @b.io", 1), http.StatusUnprocessableEntity},
		"huge email":           {strings.Replace(ok, "a@b.io", strings.Repeat("a", 250)+"@b.io", 1), http.StatusUnprocessableEntity},
		"short username":       {strings.Replace(ok, "anime_1", "ab", 1), http.StatusUnprocessableEntity},
		"username with symbol": {strings.Replace(ok, "anime_1", "<script>", 1), http.StatusUnprocessableEntity},
		"long password":        {strings.Replace(ok, "secret123", long, 1), http.StatusUnprocessableEntity},
		"unknown field":        {`{"role":"admin",` + ok[1:], http.StatusBadRequest},
		"two documents":        {ok + ok, http.StatusBadRequest},
		"body too large":       {`{"email":"` + strings.Repeat("a", 20<<10) + `"}`, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(tc.body)))
			if recorder.Code != tc.want {
				t.Errorf("status %d, want %d: %s", recorder.Code, tc.want, recorder.Body)
			}
		})
	}
}

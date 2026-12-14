package http

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mnglib/content/internal/domain"
)

func TestPublisherWritesValidateTheirInput(t *testing.T) {
	handler := NewRouter(NewHandler(&stubContentService{
		registerSource: &domain.Source{ID: 1},
		providerErr:    nil,
	}))
	source := func(kind, format, url string) string {
		return fmt.Sprintf(`{"providerSlug":"my-scan","entryId":1,"kind":%q,"number":1,"language":"es","format":%q,"externalUrl":%q}`, kind, format, url)
	}
	provider := func(slug, name, kind string) string {
		return fmt.Sprintf(`{"slug":%q,"name":%q,"kind":%q}`, slug, name, kind)
	}
	const bad = http.StatusUnprocessableEntity
	for label, tc := range map[string]struct {
		path, body string
		want       int
	}{
		"source ok":           {"/provider/sources", source("episode", "hls", ""), 201},
		"link ok":             {"/provider/sources", source("episode", "link", "https://example.org/v"), 201},
		"bad source kind":     {"/provider/sources", source("movie", "hls", ""), bad},
		"bad format":          {"/provider/sources", source("episode", "exe", ""), bad},
		"script url":          {"/provider/sources", source("episode", "link", "javascript:alert(1)"), bad},
		"plain http url":      {"/provider/sources", source("episode", "link", "http://example.org"), bad},
		"url without host":    {"/provider/sources", source("episode", "link", "https:///x"), bad},
		"provider ok":         {"/providers", provider("my-scan", "My Scan", "scan"), 201},
		"internal provider":   {"/providers", provider("mnglib-2", "MngLib", "internal"), bad},
		"bad slug":            {"/providers", provider("My Scan", "x", "scan"), bad},
		"long name":           {"/providers", provider("my-scan", strings.Repeat("x", 101), "scan"), bad},
		"filename with path":  {"/uploads", `{"sourceId":1,"filename":"../../etc/passwd"}`, bad},
		"filename dot dot":    {"/uploads", `{"sourceId":1,"filename":".."}`, bad},
		"job id not a uuid":   {"/uploads/1'--/complete", ``, http.StatusNotFound},
		"extra field":         {"/providers", `{"slug":"my-scan","name":"x","ownerId":"y"}`, bad},
	} {
		t.Run(label, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
			if recorder.Code != tc.want {
				t.Errorf("status %d, want %d: %s", recorder.Code, tc.want, recorder.Body)
			}
		})
	}
}

func TestDuplicateProviderSlugIsAConflict(t *testing.T) {
	handler := NewRouter(NewHandler(&stubContentService{providerErr: domain.ErrProviderExists}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/providers", strings.NewReader(`{"slug":"my-scan","name":"x"}`)))
	if recorder.Code != http.StatusConflict {
		t.Errorf("status %d: %s", recorder.Code, recorder.Body)
	}
}

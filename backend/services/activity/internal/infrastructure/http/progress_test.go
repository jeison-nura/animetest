package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mnglib/activity/internal/domain"
)

type progressRecorder struct {
	mockRepo
	saved domain.Progress
}

func (p *progressRecorder) UpsertProgress(_ context.Context, _ string, progress domain.Progress) error {
	p.saved = progress
	return nil
}

func TestProgressIsStampedByTheServer(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	repo := &progressRecorder{}
	request := httptest.NewRequest(http.MethodPost, "/me/progress", strings.NewReader(`{"catalogId":7,"progress":50}`))
	request.Header.Set("X-User-Id", "u")

	WithUserID(NewRouter(NewHandler(repo, func() time.Time { return now }))).ServeHTTP(httptest.NewRecorder(), request)

	if repo.saved.CatalogID != 7 || !repo.saved.UpdatedAt.Equal(now) {
		t.Fatalf("saved %+v", repo.saved)
	}
}

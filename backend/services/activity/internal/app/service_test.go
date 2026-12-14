package app

import (
	"context"
	"errors"
	"testing"

	"mnglib/activity/internal/domain"
)

type listRepositoryStub struct {
	userID string
	err    error
}

func (r *listRepositoryStub) ListAnime(_ context.Context, userID string) ([]domain.ListEntry, error) {
	r.userID = userID
	return []domain.ListEntry{{CatalogID: 42, Status: domain.StatusInProgress}}, r.err
}

func TestListAnimeUseCaseDelegatesToRepository(t *testing.T) {
	wantErr := errors.New("repository unavailable")
	repo := &listRepositoryStub{err: wantErr}

	entries, err := ListAnime(context.Background(), repo, "user-1")
	if !errors.Is(err, wantErr) {
		t.Fatalf("ListAnime() error = %v, want %v", err, wantErr)
	}
	if repo.userID != "user-1" {
		t.Fatalf("repository userID = %q, want user-1", repo.userID)
	}
	if len(entries) != 1 || entries[0].CatalogID != 42 {
		t.Fatalf("ListAnime() entries = %#v, want catalog entry 42", entries)
	}
}

package app

import (
	"errors"
	"testing"

	"mnglib/content/internal/domain"
)

func completeUploadWith(t *testing.T, storage *mockStorage) (*mockPublisher, *mockJobRepo, error) {
	t.Helper()
	sources := &mockSourceRepo{getByIDResult: &domain.Source{ID: 5, ProviderID: "p", OwnerID: strPtr("user-1"), Status: domain.StatusProcessing}}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "job-1", SourceID: 5, ObjectKey: "uploads/5/a.mp4"}}
	publisher := &mockPublisher{}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{OwnerID: strPtr("user-1")}}
	_, err := newTestService(sources, providers, jobs, storage, publisher).CompleteUpload(t.Context(), "user-1", "job-1")
	return publisher, jobs, err
}

func TestCompleteUploadRejectsAndRemovesAnOversizedObject(t *testing.T) {
	storage := &mockStorage{size: 1025}

	publisher, jobs, err := completeUploadWith(t, storage)

	if !errors.Is(err, domain.ErrInvalidUpload) {
		t.Fatalf("error = %v, want ErrInvalidUpload", err)
	}
	if publisher.requestedCalls != 0 || jobs.setStateCalls != 0 {
		t.Error("an oversized upload must not be queued")
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "uploads/5/a.mp4" {
		t.Errorf("deleted = %v", storage.deleted)
	}
}

func TestCompleteUploadRequiresTheObjectToExist(t *testing.T) {
	publisher, _, err := completeUploadWith(t, &mockStorage{sizeErr: domain.ErrInvalidUpload})

	if !errors.Is(err, domain.ErrInvalidUpload) || publisher.requestedCalls != 0 {
		t.Fatalf("error = %v, queued = %d", err, publisher.requestedCalls)
	}
}

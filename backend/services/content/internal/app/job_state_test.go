package app

import (
	"testing"

	"mnglib/content/internal/domain"
)

func TestALateFailureDoesNotUndoACompletedJob(t *testing.T) {
	sources := &mockSourceRepo{}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "j", SourceID: 5, State: "completed"}}
	svc := newTestService(sources, nil, jobs, &mockStorage{}, &mockPublisher{})

	if err := svc.HandleTranscodeFailed(t.Context(), "j", 5, "boom"); err != nil {
		t.Fatal(err)
	}
	if sources.setStatusCalls != 0 || jobs.setStateCalls != 0 {
		t.Fatal("a completed job must stay completed")
	}
}

func TestCompleteUploadDoesNotQueueAJobThatIsUploading(t *testing.T) {
	sources := &mockSourceRepo{getByIDResult: &domain.Source{ID: 5, ProviderID: "p", OwnerID: strPtr("user-1")}}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "j", SourceID: 5, State: "uploading"}}
	publisher := &mockPublisher{}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{OwnerID: strPtr("user-1")}}

	if _, err := newTestService(sources, providers, jobs, &mockStorage{}, publisher).CompleteUpload(t.Context(), "user-1", "j"); err != nil {
		t.Fatal(err)
	}
	if publisher.requestedCalls != 0 {
		t.Fatal("the job is already being processed")
	}
}

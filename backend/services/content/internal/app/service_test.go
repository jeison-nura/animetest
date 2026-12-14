package app

import (
	"context"
	"errors"
	"testing"

	"mnglib/content/internal/domain"
)

func TestGetStreamHandle_ReadyButUnreviewedSource(t *testing.T) {
	sources := &mockSourceRepo{
		getByIDResult: &domain.Source{
			ID:         1,
			ProviderID: "provider-1",
			Status:     domain.StatusReady,
			Format:     domain.FormatHLS,
		},
	}
	providers := &mockProviderRepo{
		getBySlugResult: &domain.Provider{
			ID:      "provider-1",
			OwnerID: strPtr("user-1"),
		},
	}
	storage := &mockStorage{presignGetURL: "https://media.example.com/signed"}
	svc := newTestService(sources, providers, nil, storage, nil)
	svc.roles = &mockRoleAuthorizer{}

	handle, err := svc.GetStreamHandle(t.Context(), "user-1", 1)
	if err != domain.ErrNotFound || handle != nil || storage.presignGetCalls != 0 {
		t.Fatalf("ready source without approval must not get a grant: handle=%v err=%v", handle, err)
	}
}

func TestUnreviewedSourcesAreNotListedOrSigned(t *testing.T) {
	sources := &mockSourceRepo{
		listResult: []*domain.Source{{ID: 1, Status: domain.StatusReady}},
		getByIDResult: &domain.Source{
			ID: 1, ProviderID: "provider-1", Status: domain.StatusReady, Format: domain.FormatHLS,
		},
	}
	providers := &mockProviderRepo{
		getBySlugResult: &domain.Provider{OwnerID: strPtr("user-1")},
	}
	storage := &mockStorage{presignGetURL: "https://media.example.test/unreviewed"}
	svc := newTestService(sources, providers, nil, storage, nil)
	svc.roles = &mockRoleAuthorizer{}
	listed, err := svc.ListSourcesByEntry(t.Context(), 1, domain.KindEpisode, 1)
	if err != nil || len(listed) != 0 {
		t.Fatalf("unreviewed sources must not be listed, got %v, %v", listed, err)
	}
	if _, err := svc.GetStreamHandle(t.Context(), "user-1", 1); err == nil {
		t.Fatal("owner must not receive media grant before admin approval")
	}
	sources.getByIDResult.Format = domain.FormatImages
	if _, err := svc.GetSignedPages(t.Context(), "user-1", 1); err == nil {
		t.Fatal("owner must not receive page grants before admin approval")
	}
	if storage.presignGetCalls != 0 {
		t.Fatalf("unreviewed media must never be presigned, got %d calls", storage.presignGetCalls)
	}
}

func TestGetStreamHandle_NotReady(t *testing.T) {
	sources := &mockSourceRepo{
		getByIDResult: &domain.Source{
			ID:         1,
			ProviderID: "provider-1",
			Status:     domain.StatusProcessing,
			Format:     domain.FormatHLS,
		},
	}
	providers := &mockProviderRepo{
		getBySlugResult: &domain.Provider{
			ID:      "provider-1",
			OwnerID: strPtr("user-1"),
		},
	}
	svc := newTestService(sources, providers, nil, &mockStorage{}, nil)

	_, err := svc.GetStreamHandle(t.Context(), "user-1", 1)
	if err == nil {
		t.Fatal("expected error for processing source")
	}
	if err != domain.ErrNotFound {
		t.Errorf("unreviewed processing source must remain hidden, got %v", err)
	}
}

func TestGetStreamHandle_NotOwner(t *testing.T) {
	sources := &mockSourceRepo{
		getByIDResult: &domain.Source{
			ID:         1,
			ProviderID: "provider-1",
			Status:     domain.StatusReady,
			Format:     domain.FormatHLS,
		},
	}
	providers := &mockProviderRepo{
		getBySlugResult: &domain.Provider{
			ID:      "provider-1",
			OwnerID: strPtr("other-user"),
		},
	}
	storage := &mockStorage{presignGetURL: "https://media.example.com/signed"}
	svc := newTestService(sources, providers, nil, storage, nil)
	svc.roles = &mockRoleAuthorizer{} // admins may preview; this user is not one

	_, err := svc.GetStreamHandle(t.Context(), "user-1", 1)
	if err == nil {
		t.Fatal("expected error for non-owner")
	}
	if err != domain.ErrNotFound {
		t.Errorf("expected ErrNotFound for non-owner, got %v", err)
	}
}

func TestGetStreamHandle_UnsupportedFormat(t *testing.T) {
	sources := &mockSourceRepo{
		getByIDResult: &domain.Source{
			ID:         1,
			ProviderID: "provider-1",
			Status:     domain.StatusReady,
			Format:     domain.FormatImages,
		},
	}
	providers := &mockProviderRepo{
		getBySlugResult: &domain.Provider{
			ID:      "provider-1",
			OwnerID: strPtr("user-1"),
		},
	}
	svc := newTestService(sources, providers, nil, &mockStorage{}, nil)

	_, err := svc.GetStreamHandle(t.Context(), "user-1", 1)
	if err != domain.ErrNotFound {
		t.Errorf("unreviewed source must remain hidden even with wrong format, got %v", err)
	}
}

func TestRegisterSource_ProviderNotFound(t *testing.T) {
	providers := &mockProviderRepo{getBySlugErr: domain.ErrProviderNotFound}
	svc := newTestService(&mockSourceRepo{}, providers, nil, &mockStorage{}, nil)

	req := RegisterSourceRequest{ProviderSlug: "nonexistent", EntryID: 1}
	_, err := svc.RegisterSource(t.Context(), "user-1", req)
	if err != domain.ErrProviderNotFound {
		t.Errorf("expected ErrProviderNotFound, got %v", err)
	}
}

func TestRegisterSource_ProviderLookupFails(t *testing.T) {
	providers := &mockProviderRepo{getBySlugErr: context.DeadlineExceeded}
	svc := newTestService(sources(), providers, nil, &mockStorage{}, nil)

	req := RegisterSourceRequest{ProviderSlug: "mnglib"}
	_, err := svc.RegisterSource(t.Context(), "user-1", req)
	if err == nil {
		t.Fatal("expected error for provider lookup failure")
	}
	if err == domain.ErrProviderNotFound {
		t.Error("infrastructure error should not be masked as ErrProviderNotFound")
	}
}

func TestRegisterSource_SetsOwnerID(t *testing.T) {
	sources := &mockSourceRepo{}
	providers := &mockProviderRepo{
		getBySlugResult: &domain.Provider{ID: "provider-1", OwnerID: strPtr("user-1")},
	}
	svc := newTestService(sources, providers, nil, &mockStorage{}, nil)

	req := RegisterSourceRequest{
		ProviderSlug: "provider-1",
		EntryID:      1,
		Kind:         domain.KindEpisode,
		Number:       1,
		Language:     "en",
		Format:       domain.FormatHLS,
	}
	source, err := svc.RegisterSource(t.Context(), "user-1", req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if source.OwnerID == nil || *source.OwnerID != "user-1" {
		t.Errorf("expected OwnerID to be user-1, got %v", source.OwnerID)
	}
	if sources.lastInserted == nil {
		t.Error("expected Insert to be called")
	}
}

func TestPublisherWriteRequiresCurrentRoleAndOwnedProvider(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed bool
		roleErr error
		ownerID string
	}{
		{"member", false, nil, "user-1"},
		{"revoked publisher", false, nil, "user-1"},
		{"other publisher", true, nil, "someone-else"},
		{"Auth unavailable", false, context.DeadlineExceeded, "user-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			providers := &mockProviderRepo{
				getBySlugResult: &domain.Provider{OwnerID: strPtr(tc.ownerID)},
			}
			sources := &mockSourceRepo{}
			svc := newTestService(sources, providers, nil, &mockStorage{}, nil)
			svc.roles = &mockRoleAuthorizer{allowed: tc.allowed, err: tc.roleErr}

			_, err := svc.RegisterSource(t.Context(), "user-1",
				RegisterSourceRequest{ProviderSlug: "provider-1", EntryID: 1})
			if err == nil || sources.lastInserted != nil {
				t.Fatalf("publisher write must be denied, got err=%v inserted=%v", err, sources.lastInserted)
			}
			if tc.roleErr != nil && !errors.Is(err, tc.roleErr) {
				t.Fatalf("role-check failure must be surfaced, got %v", err)
			}
		})
	}
}

func TestMemberCannotCreateProvider(t *testing.T) {
	svc := newTestService(nil, &mockProviderRepo{}, nil, &mockStorage{}, nil)
	svc.roles = &mockRoleAuthorizer{allowed: false}
	if _, err := svc.CreateProvider(t.Context(), "user-1", "slug", "Name", domain.ProviderScan); err == nil {
		t.Fatal("member must not create provider")
	}
}

func TestStartUploadDeniesMemberAndOtherPublisherBeforeSigning(t *testing.T) {
	for _, tc := range []struct {
		name, owner string
		allowed     bool
	}{
		{"member", "user-1", false},
		{"other publisher", "someone-else", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sources := &mockSourceRepo{getByIDResult: &domain.Source{
				ID: 5, ProviderID: "provider-1", Status: domain.StatusProcessing,
			}}
			providers := &mockProviderRepo{getBySlugResult: &domain.Provider{
				OwnerID: strPtr(tc.owner),
			}}
			storage := &mockStorage{}
			jobs := &mockJobRepo{}
			svc := newTestService(sources, providers, jobs, storage, nil)
			svc.roles = &mockRoleAuthorizer{allowed: tc.allowed}
			_, err := svc.StartUpload(t.Context(), "user-1", StartUploadRequest{
				SourceID: 5, Filename: "sample.mp4",
			})
			if err == nil || storage.presignPutCalls != 0 || jobs.insertCalls != 0 {
				t.Fatalf("unauthorized upload must not sign/create job: err=%v puts=%d jobs=%d",
					err, storage.presignPutCalls, jobs.insertCalls)
			}
		})
	}
}

func TestStartUploadOwnedPublisherCanSign(t *testing.T) {
	sources := &mockSourceRepo{getByIDResult: &domain.Source{
		ID: 5, ProviderID: "provider-1", Status: domain.StatusProcessing,
	}}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{OwnerID: strPtr("user-1")}}
	storage := &mockStorage{}
	jobs := &mockJobRepo{}
	svc := newTestService(sources, providers, jobs, storage, nil)
	if _, err := svc.StartUpload(t.Context(), "user-1", StartUploadRequest{
		SourceID: 5, Filename: "sample.mp4",
	}); err != nil || storage.presignPutCalls != 1 || jobs.insertCalls != 1 {
		t.Fatalf("owned publisher upload should sign once: err=%v puts=%d jobs=%d",
			err, storage.presignPutCalls, jobs.insertCalls)
	}
}

func TestRevokedPublisherCannotCompleteOrInspectJob(t *testing.T) {
	sources := &mockSourceRepo{getByIDResult: &domain.Source{
		ID: 5, ProviderID: "provider-1",
	}}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{OwnerID: strPtr("user-1")}}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "job-1", SourceID: 5}}
	publisher := &mockPublisher{}
	svc := newTestService(sources, providers, jobs, &mockStorage{}, publisher)
	svc.roles = &mockRoleAuthorizer{allowed: false}

	if _, err := svc.CompleteUpload(t.Context(), "user-1", "job-1"); err == nil {
		t.Fatal("revoked publisher must not complete job")
	}
	if _, err := svc.GetJob(t.Context(), "user-1", "job-1"); err == nil {
		t.Fatal("revoked publisher must not inspect job")
	}
	if publisher.requestedCalls != 0 || jobs.setStateCalls != 0 {
		t.Fatal("revoked publisher must not enqueue or mutate job")
	}
}

func TestHandleTranscodeFailed_SetsSourceFailed(t *testing.T) {
	sources := &mockSourceRepo{}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "job-1", SourceID: 5}}
	publisher := &mockPublisher{}
	svc := newTestService(sources, nil, jobs, &mockStorage{}, publisher)

	err := svc.HandleTranscodeFailed(t.Context(), "job-1", 5, "transcode failed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sources.setStatusCalls == 0 {
		t.Error("expected SetStatus to be called")
	}
	if sources.lastStatus != domain.StatusFailed {
		t.Errorf("expected status failed, got %s", sources.lastStatus)
	}
}

func TestHandleTranscodeProgress_SetsTranscodingState(t *testing.T) {
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "job-1", SourceID: 5}}
	svc := newTestService(nil, nil, jobs, &mockStorage{}, nil)

	if err := svc.HandleTranscodeProgress(t.Context(), "job-1", 5, 50); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if jobs.setStateCalls == 0 {
		t.Error("expected SetState to be called")
	}
}

func TestCompleteUpload_PublishesTranscodeRequested(t *testing.T) {
	sources := &mockSourceRepo{
		getByIDResult: &domain.Source{
			ID:         5,
			ProviderID: "provider-1",
			OwnerID:    strPtr("user-1"),
			Status:     domain.StatusProcessing,
		},
	}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "job-1", SourceID: 5, ObjectKey: "uploads/5/file.mp4"}}
	publisher := &mockPublisher{}
	svc := newTestService(sources, &mockProviderRepo{
		getBySlugResult: &domain.Provider{OwnerID: strPtr("user-1")},
	}, jobs, &mockStorage{}, publisher)

	job, err := svc.CompleteUpload(t.Context(), "user-1", "job-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if publisher.requestedCalls != 1 {
		t.Errorf("expected 1 transcode requested event, got %d", publisher.requestedCalls)
	}
	if job.State != "uploaded" {
		t.Errorf("expected state uploaded, got %s", job.State)
	}
}

func TestCompleteUpload_DeniedForNonOwner(t *testing.T) {
	sources := &mockSourceRepo{
		getByIDResult: &domain.Source{
			ID:         5,
			ProviderID: "provider-1",
			OwnerID:    strPtr("other-user"),
		},
	}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "job-1", SourceID: 5}}
	svc := newTestService(sources, &mockProviderRepo{
		getBySlugResult: &domain.Provider{OwnerID: strPtr("other-user")},
	}, jobs, &mockStorage{}, nil)

	_, err := svc.CompleteUpload(t.Context(), "user-1", "job-1")
	if err == nil {
		t.Fatal("expected error for non-owner")
	}
	if err != domain.ErrNotFound {
		t.Errorf("expected ErrNotFound for non-owner, got %v", err)
	}
}

func TestGetJob_DeniedForNonOwner(t *testing.T) {
	sources := &mockSourceRepo{
		getByIDResult: &domain.Source{
			ID:         5,
			ProviderID: "provider-1",
			OwnerID:    strPtr("other-user"),
		},
	}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "job-1", SourceID: 5}}
	svc := newTestService(sources, &mockProviderRepo{
		getBySlugResult: &domain.Provider{OwnerID: strPtr("other-user")},
	}, jobs, &mockStorage{}, nil)

	_, err := svc.GetJob(t.Context(), "user-1", "job-1")
	if err == nil {
		t.Fatal("expected error for non-owner")
	}
	if err != domain.ErrNotFound {
		t.Errorf("expected ErrNotFound for non-owner, got %v", err)
	}
}

func TestCreateProvider_SetsOwnerID(t *testing.T) {
	providers := &mockProviderRepo{}
	svc := newTestService(nil, providers, nil, &mockStorage{}, nil)

	provider, err := svc.CreateProvider(t.Context(), "user-1", "scan-provider", "My Scan Provider", domain.ProviderScan)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if provider.OwnerID == nil || *provider.OwnerID != "user-1" {
		t.Errorf("expected OwnerID to be user-1, got %v", provider.OwnerID)
	}
}

func TestIsSupportedStorageProvider(t *testing.T) {
	if !IsSupportedStorageProvider("s3") {
		t.Error("s3 should be supported")
	}
	if !IsSupportedStorageProvider("minio") {
		t.Error("minio should be supported")
	}
	if !IsSupportedStorageProvider("MINIO") {
		t.Error("MINIO (case insensitive) should be supported")
	}
	if IsSupportedStorageProvider("azure") {
		t.Error("azure should not be supported yet")
	}
	if IsSupportedStorageProvider("") {
		t.Error("empty string should not be supported")
	}
}

func strPtr(s string) *string {
	return &s
}

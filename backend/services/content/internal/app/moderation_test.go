package app

import (
	"errors"
	"testing"

	"mnglib/content/internal/domain"
)

func moderationFixture(isAdmin bool) (*Service, *mockSourceRepo, *mockPublisher) {
	sources := &mockSourceRepo{getByIDResult: &domain.Source{ID: 7, ProviderID: "scan", Status: domain.StatusReady}}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{Slug: "scan", OwnerID: strPtr("owner")}}
	events := &mockPublisher{}
	service := newTestService(sources, providers, &mockJobRepo{}, &mockStorage{}, events)
	service.roles = &mockRoleAuthorizer{allowed: isAdmin}
	return service, sources, events
}

func TestOnlyAdminsModerate(t *testing.T) {
	service, sources, _ := moderationFixture(false)
	if err := service.Moderate(t.Context(), "someone", 7, domain.ReviewApproved, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("approve without role: %v", err)
	}
	if _, err := service.ListForReview(t.Context(), "someone", domain.ReviewPending); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("queue without role: %v", err)
	}
	if len(sources.reviews) != 0 {
		t.Errorf("reviews recorded: %v", sources.reviews)
	}
}

func TestAdminCannotApproveTheirOwnSource(t *testing.T) {
	service, sources, _ := moderationFixture(true)
	if err := service.Moderate(t.Context(), "owner", 7, domain.ReviewApproved, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("own source: %v", err)
	}
	if len(sources.reviews) != 0 {
		t.Fatalf("reviews recorded: %v", sources.reviews)
	}
	// Withdrawing your own content is always allowed.
	if err := service.Moderate(t.Context(), "owner", 7, domain.ReviewTakenDown, "wrong file"); err != nil {
		t.Fatalf("own takedown: %v", err)
	}
}

func TestRejectAndTakedownNeedAReason(t *testing.T) {
	service, sources, _ := moderationFixture(true)
	for _, to := range []domain.ReviewStatus{domain.ReviewRejected, domain.ReviewTakenDown} {
		if err := service.Moderate(t.Context(), "admin", 7, to, "  "); !errors.Is(err, domain.ErrReasonRequired) {
			t.Errorf("%s without reason: %v", to, err)
		}
	}
	if err := service.Moderate(t.Context(), "admin", 7, domain.ReviewPending, "x"); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Errorf("back to pending: %v", err)
	}
	if len(sources.reviews) != 0 {
		t.Errorf("reviews recorded: %v", sources.reviews)
	}
}

func TestOnlyTakedownPublishesAnEvent(t *testing.T) {
	service, sources, events := moderationFixture(true)
	if err := service.Moderate(t.Context(), "admin", 7, domain.ReviewApproved, ""); err != nil {
		t.Fatal(err)
	}
	if len(events.takenDown) != 0 {
		t.Fatalf("approve published %v", events.takenDown)
	}
	if err := service.Moderate(t.Context(), "admin", 7, domain.ReviewTakenDown, "rights"); err != nil {
		t.Fatal(err)
	}
	if len(events.takenDown) != 1 || events.takenDown[0] != 7 {
		t.Fatalf("takedown events = %v", events.takenDown)
	}
	sources.reviewErr = domain.ErrInvalidTransition
	if err := service.Moderate(t.Context(), "admin", 7, domain.ReviewTakenDown, "rights"); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("refused transition: %v", err)
	}
	if len(events.takenDown) != 1 {
		t.Fatalf("refused takedown published %v", events.takenDown)
	}
}

// A second upload finished after approval would replace reviewed media.
func TestAReadySourceAcceptsNoFurtherUpload(t *testing.T) {
	sources := &mockSourceRepo{getByIDResult: &domain.Source{ID: 7, ProviderID: "scan", Status: domain.StatusReady}}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{OwnerID: strPtr("owner")}}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "j2", SourceID: 7, State: "pending_upload"}}
	events := &mockPublisher{}
	service := newTestService(sources, providers, jobs, &mockStorage{size: 1}, events)

	if _, err := service.CompleteUpload(t.Context(), "owner", "j2"); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("complete on a ready source: %v", err)
	}
	if events.requestedCalls != 0 {
		t.Fatal("transcode was requested for a ready source")
	}
}

// If ownership cannot be established, it cannot be ruled out either.
func TestApprovalFailsClosedWhenTheOwnerIsUnknown(t *testing.T) {
	lookupDown := errors.New("database down")
	for name, providerErr := range map[string]error{"lookup fails": lookupDown, "provider missing": domain.ErrProviderNotFound} {
		service, sources, _ := moderationFixture(true)
		service.providers = &mockProviderRepo{getBySlugErr: providerErr}
		if err := service.Moderate(t.Context(), "admin", 7, domain.ReviewApproved, ""); !errors.Is(err, providerErr) {
			t.Errorf("%s: error = %v", name, err)
		}
		if len(sources.reviews) != 0 {
			t.Errorf("%s: approved anyway", name)
		}
	}
}

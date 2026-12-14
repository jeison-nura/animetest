package app

import (
	"errors"
	"testing"

	"mnglib/content/internal/domain"
)

func TestUploadsMustMatchTheSourceFormat(t *testing.T) {
	cases := []struct {
		format   domain.SourceFormat
		filename string
		ok       bool
	}{
		{domain.FormatImages, "chapter.zip", true},
		{domain.FormatImages, "chapter.CBZ", true},
		{domain.FormatImages, "chapter.mp4", false},
		{domain.FormatHLS, "episode.mp4", true},
		{domain.FormatHLS, "episode.zip", false}, // the worker would treat it as pages
		{domain.FormatLink, "episode.mp4", false},
	}
	for _, tc := range cases {
		sources := &mockSourceRepo{getByIDResult: &domain.Source{ID: 5, Status: domain.StatusProcessing, Format: tc.format}}
		providers := &mockProviderRepo{getBySlugResult: &domain.Provider{OwnerID: strPtr("owner")}}
		storage := &mockStorage{}
		service := newTestService(sources, providers, &mockJobRepo{}, storage, nil)

		_, err := service.StartUpload(t.Context(), "owner", StartUploadRequest{SourceID: 5, Filename: tc.filename})
		if tc.ok && err != nil {
			t.Errorf("%s %s: %v", tc.format, tc.filename, err)
		}
		if !tc.ok && (!errors.Is(err, domain.ErrInvalidUpload) || storage.presignPutCalls != 0) {
			t.Errorf("%s %s: err = %v, signed = %d", tc.format, tc.filename, err, storage.presignPutCalls)
		}
	}
}

func TestAProcessedChapterBecomesReadyWithItsPages(t *testing.T) {
	sources := &mockSourceRepo{}
	jobs := &mockJobRepo{getResult: &domain.UploadJob{ID: "j", SourceID: 9}}
	events := &mockPublisher{}
	service := newTestService(sources, nil, jobs, &mockStorage{}, events)

	pages := []PageInfo{{PageNumber: 1, ImageKey: "media/9/pages/0001.webp", Width: 800, Height: 1200}}
	if err := service.HandleChapterProcessed(t.Context(), "j", 9, pages); err != nil {
		t.Fatal(err)
	}
	if len(sources.pages) != 1 || sources.lastStatus != domain.StatusReady || events.readyCalls != 1 {
		t.Fatalf("pages = %v, status = %s, ready events = %d", sources.pages, sources.lastStatus, events.readyCalls)
	}
	if err := service.HandleChapterProcessed(t.Context(), "j", 8, pages); !errors.Is(err, domain.ErrJobNotFound) {
		t.Errorf("job of another source: %v", err)
	}
}

func TestPagesAreSignedOnlyForPlayableChapters(t *testing.T) {
	source := &domain.Source{ID: 9, Format: domain.FormatImages, Status: domain.StatusReady, ReviewStatus: domain.ReviewApproved}
	sources := &mockSourceRepo{getByIDResult: source, pages: []PageInfo{
		{PageNumber: 1, ImageKey: "media/9/pages/0001.webp", Width: 800, Height: 1200},
		{PageNumber: 2, ImageKey: "media/9/pages/0002.webp", Width: 800, Height: 1100},
	}}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{Status: "active"}}
	storage := &mockStorage{}
	service := newTestService(sources, providers, nil, storage, nil)
	service.roles = &mockRoleAuthorizer{}

	pages, err := service.GetSignedPages(t.Context(), "viewer", 9)
	if err != nil || len(pages) != 2 || pages[1] != (SignedPage{Number: 2, URL: "https://media.test/media/9/pages/0002.webp?signed", Width: 800, Height: 1100}) {
		t.Fatalf("pages = %+v, %v", pages, err)
	}

	source.ReviewStatus = domain.ReviewTakenDown
	storage.presignGetCalls = 0
	if _, err := service.GetSignedPages(t.Context(), "viewer", 9); !errors.Is(err, domain.ErrNotFound) || storage.presignGetCalls != 0 {
		t.Fatalf("taken down: %v, signed %d", err, storage.presignGetCalls)
	}
	source.ReviewStatus, source.Format = domain.ReviewApproved, domain.FormatHLS
	if _, err := service.GetSignedPages(t.Context(), "viewer", 9); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("video has no pages: %v", err)
	}
}

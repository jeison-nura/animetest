package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

// Runs against a migrated database: TEST_DATABASE_URL=postgres://...
func TestReviewDecidesWhatViewersSee(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, sqlDB, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	providers, sources, jobs := NewProviderRepo(db), NewSourceRepo(db), NewJobRepo(db)

	run := time.Now().UnixNano()
	entry := run % 1_000_000_000
	add := func(name string, status domain.SourceStatus) *domain.Source {
		slug := fmt.Sprintf("%s-%d", name, run)
		if err := providers.Create(ctx, &domain.Provider{Slug: slug, Name: name, Kind: domain.ProviderScan, Status: "active"}); err != nil {
			t.Fatal(err)
		}
		source := &domain.Source{ProviderID: slug, EntryID: entry, Kind: domain.KindEpisode, Number: 1, Language: "es", Format: domain.FormatHLS, Status: status}
		if err := sources.Insert(ctx, source); err != nil {
			t.Fatal(err)
		}
		return source
	}
	visible := func() []string {
		listed, err := sources.ListByEntry(ctx, entry, domain.KindEpisode, 1)
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, s := range listed {
			names = append(names, s.ProviderName)
		}
		return names
	}
	review := func(id int64, to domain.ReviewStatus, want error) {
		t.Helper()
		if err := sources.Review(ctx, id, to, "admin", "because"); !errors.Is(err, want) {
			t.Fatalf("review %d -> %s: got %v, want %v", id, to, err, want)
		}
	}

	zeta, alpha := add("zeta", domain.StatusReady), add("Alpha", domain.StatusReady)
	busy := add("busy", domain.StatusProcessing)
	if got := visible(); len(got) != 0 {
		t.Fatalf("before review: %v", got)
	}

	review(busy.ID, domain.ReviewApproved, domain.ErrInvalidTransition) // nothing to watch yet
	review(zeta.ID, domain.ReviewTakenDown, domain.ErrInvalidTransition)
	review(zeta.ID, domain.ReviewApproved, nil)
	review(zeta.ID, domain.ReviewRejected, domain.ErrInvalidTransition)
	review(alpha.ID, domain.ReviewRejected, nil)
	review(alpha.ID, domain.ReviewApproved, nil) // an admin can reverse a decision
	review(-1, domain.ReviewApproved, domain.ErrNotFound)
	if got := fmt.Sprint(visible()); got != "[Alpha zeta]" {
		t.Fatalf("approved, A-Z: %s", got)
	}
	review(zeta.ID, domain.ReviewTakenDown, nil)
	if got := fmt.Sprint(visible()); got != "[Alpha]" {
		t.Fatalf("after takedown: %s", got)
	}

	pending := add("pending", domain.StatusReady)
	job := &domain.UploadJob{SourceID: pending.ID, State: "transcoding"}
	if err := jobs.Insert(ctx, job); err != nil {
		t.Fatal(err)
	}
	review(pending.ID, domain.ReviewApproved, domain.ErrInvalidTransition) // media still changing
	if err := jobs.SetState(ctx, job.ID, "completed", 100, ""); err != nil {
		t.Fatal(err)
	}
	review(pending.ID, domain.ReviewApproved, nil)

	queue, err := sources.ListForReview(ctx, domain.ReviewTakenDown, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range queue {
		if item.ID == zeta.ID {
			if item.ProviderName != "zeta" || item.ReviewReason != "because" || item.ReviewStatus != domain.ReviewTakenDown {
				t.Fatalf("queue item = %+v", item)
			}
			return
		}
	}
	t.Fatal("taken down source missing from the queue")
}

// A second processing run must not leave pages of the previous one behind.
func TestInsertPagesReplacesTheChapter(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, sqlDB, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	sources := NewSourceRepo(db)
	source := &domain.Source{ProviderID: "mnglib", EntryID: time.Now().UnixNano() % 1_000_000_000, Kind: domain.KindChapter, Number: 1, Language: "es", Format: domain.FormatImages, Status: domain.StatusProcessing}
	if err := sources.Insert(ctx, source); err != nil {
		t.Fatal(err)
	}
	for _, pages := range [][]app.PageInfo{
		{{PageNumber: 1, ImageKey: "a"}, {PageNumber: 2, ImageKey: "b"}},
		{{PageNumber: 1, ImageKey: "c"}},
	} {
		if err := sources.InsertPages(ctx, source.ID, pages); err != nil {
			t.Fatal(err)
		}
	}
	got, err := sources.ListReadyPages(ctx, source.ID)
	if err != nil || len(got) != 1 || got[0].ImageKey != "c" {
		t.Fatalf("pages = %+v, %v", got, err)
	}
}

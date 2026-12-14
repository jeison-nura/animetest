package postgres

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"mnglib/content/internal/domain"
)

// Runs against a migrated database: TEST_DATABASE_URL=postgres://...
func TestEventsAreStoredWithTheChangeThatCausesThem(t *testing.T) {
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
	sources, jobs, outbox := NewSourceRepo(db), NewJobRepo(db), NewOutbox(db)

	source := &domain.Source{ProviderID: "mnglib", EntryID: time.Now().UnixNano() % 1_000_000_000, Kind: domain.KindEpisode, Number: 1, Language: "es", Format: domain.FormatHLS, Status: domain.StatusProcessing}
	if err := sources.Insert(ctx, source); err != nil {
		t.Fatal(err)
	}
	job := &domain.UploadJob{SourceID: source.ID, State: "pending_upload", ObjectKey: "uploads/a.mp4"}
	if err := jobs.Insert(ctx, job); err != nil {
		t.Fatal(err)
	}

	// subjects returns the pending events of this source and checks their payload.
	subjects := func() []string {
		t.Helper()
		pending, err := outbox.Pending(ctx, 10_000)
		if err != nil {
			t.Fatal(err)
		}
		found := []string{}
		for _, event := range pending {
			var payload struct {
				SourceID, EntryID, Version int64
				JobID, Bucket, Key, Kind   string
				Number                     float64
			}
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if payload.SourceID != source.ID {
				continue
			}
			if event.Subject == domain.EventTranscodeRequested && (payload.JobID != job.ID || payload.Bucket != "media" || payload.Key != "uploads/a.mp4") {
				t.Fatalf("transcode payload = %s", event.Payload)
			}
			// Catalog only knows source ids, so visibility events say what each one is.
			if (event.Subject == domain.EventSourceApproved || event.Subject == domain.EventSourceTakenDown) &&
				(payload.EntryID != source.EntryID || payload.Kind != "episode" || payload.Number != 1 || payload.Version <= 0) {
				t.Fatalf("visibility payload = %s", event.Payload)
			}
			found = append(found, event.Subject)
		}
		return found
	}
	want := func(events ...string) {
		t.Helper()
		if got := subjects(); !slices.Equal(got, events) {
			t.Fatalf("events = %v, want %v", got, events)
		}
	}

	for range 2 {
		if err := jobs.QueueTranscode(ctx, job.ID, "media"); err != nil {
			t.Fatal(err)
		}
	}
	want(domain.EventTranscodeRequested)
	if got, err := jobs.GetByID(ctx, job.ID); err != nil || got.State != "uploaded" {
		t.Fatalf("job = %+v, %v", got, err)
	}

	for range 2 { // a redelivery from the worker
		if err := sources.MarkReady(ctx, source.ID, "playlist.m3u8"); err != nil {
			t.Fatal(err)
		}
	}
	want(domain.EventTranscodeRequested, domain.EventSourceReady)
	if err := jobs.SetState(ctx, job.ID, "completed", 100, ""); err != nil {
		t.Fatal(err)
	}

	if err := sources.Review(ctx, source.ID, domain.ReviewTakenDown, "admin", "no"); err == nil {
		t.Fatal("an unapproved source cannot be taken down")
	}
	if err := sources.Review(ctx, source.ID, domain.ReviewApproved, "admin", ""); err != nil {
		t.Fatal(err)
	}
	want(domain.EventTranscodeRequested, domain.EventSourceReady, domain.EventSourceApproved)
	if err := sources.Review(ctx, source.ID, domain.ReviewTakenDown, "admin", "no"); err != nil {
		t.Fatal(err)
	}
	want(domain.EventTranscodeRequested, domain.EventSourceReady, domain.EventSourceApproved, domain.EventSourceTakenDown)

	pending, err := outbox.Pending(ctx, 10_000)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range pending {
		if err := outbox.Delete(ctx, event.ID); err != nil {
			t.Fatal(err)
		}
	}
	want()
}

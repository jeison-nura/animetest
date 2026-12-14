package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

// Runs against a migrated database: TEST_DATABASE_URL=postgres://...
func TestJobStateOnlyMovesForward(t *testing.T) {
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

	source := &domain.Source{ProviderID: "mnglib", EntryID: 1, Kind: domain.KindEpisode, Number: float64(time.Now().UnixNano() % 100000), Language: "es", Format: domain.FormatHLS, Status: domain.StatusProcessing}
	if err := NewSourceRepo(db).Insert(ctx, source); err != nil {
		t.Fatal(err)
	}
	var repo app.JobRepo = NewJobRepo(db)
	job := &domain.UploadJob{SourceID: source.ID, State: "pending_upload"}
	if err := repo.Insert(ctx, job); err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct{ set, want string }{
		{"transcoding", "transcoding"}, // the worker can be faster than the API
		{"uploaded", "transcoding"},
		{"uploading", "uploading"},
		{"completed", "completed"},
		{"uploaded", "completed"},
		{"transcoding", "completed"},
		{"failed", "completed"},
	} {
		if err := repo.SetState(ctx, job.ID, step.set, 0, ""); err != nil {
			t.Fatalf("set %s: %v", step.set, err)
		}
		got, err := repo.GetByID(ctx, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.State != step.want {
			t.Fatalf("after set %s: state = %s, want %s", step.set, got.State, step.want)
		}
	}
}

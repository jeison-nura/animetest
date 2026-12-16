package storage

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mnglib/content/internal/domain"
)

// The size seen before downloading can be stale: the upload link stays valid,
// so the object may grow. The limit has to hold on the bytes written.
func TestDownloadNeverWritesPastTheLimit(t *testing.T) {
	object := bytes.Repeat([]byte("x"), 12<<20)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "a.mp4", time.Time{}, bytes.NewReader(object))
	}))
	defer server.Close()
	store, err := NewObjectStore(context.Background(), StorageConfig{
		Provider: "minio", Endpoint: server.URL, Region: "us-east-1",
		AccessKey: "k", SecretKey: "s", UsePathStyle: true, Bucket: "media",
	})
	if err != nil {
		t.Fatal(err)
	}

	destination := filepath.Join(t.TempDir(), "in.mp4")
	err = store.Download(context.Background(), "uploads/1/a.mp4", destination, 1<<20)

	if !errors.Is(err, domain.ErrInvalidUpload) {
		t.Fatalf("error = %v, want ErrInvalidUpload", err)
	}
	if info, err := os.Stat(destination); err != nil || info.Size() > 1<<20 {
		t.Fatalf("wrote %v bytes (%v)", info.Size(), err)
	}

	if err := store.Download(context.Background(), "uploads/1/a.mp4", destination, int64(len(object))); err != nil {
		t.Fatalf("an object at the limit must download: %v", err)
	}
}

package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"mnglib/content/internal/domain"
)

func TestPresignedURLsUseThePublicEndpoint(t *testing.T) {
	store, err := NewObjectStore(context.Background(), StorageConfig{
		Provider: "minio", Endpoint: "http://minio:9000", PublicEndpoint: "http://media.example:9000",
		Region: "us-east-1", AccessKey: "k", SecretKey: "s", UsePathStyle: true, Bucket: "media",
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, presign := range map[string]func(context.Context, string, time.Duration) (string, error){
		"put": store.PresignPut, "get": store.PresignGet,
	} {
		raw, err := presign(context.Background(), "uploads/1/a.mp4", time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Host != "media.example:9000" {
			t.Errorf("%s: got %q", name, raw)
		}
	}
}

// A publisher uploads with a plain HTTP client, so the signature must not
// require SDK-only headers. Set S3_TEST_ENDPOINT to a MinIO with bucket "media".
func TestPresignedPutAcceptsAPlainUpload(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT not set")
	}
	store, err := NewObjectStore(context.Background(), StorageConfig{
		Provider: "minio", Endpoint: "http://unreachable.invalid:9000", PublicEndpoint: endpoint,
		Region: "us-east-1", AccessKey: os.Getenv("S3_TEST_ACCESS_KEY"), SecretKey: os.Getenv("S3_TEST_SECRET_KEY"), UsePathStyle: true, Bucket: "media",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := store.PresignPut(context.Background(), "uploads/1/a.mp4", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPut, raw, strings.NewReader("video-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("status %d: %s", response.StatusCode, body)
	}

	// The same object through the internal client: size, then removal.
	internal, err := NewObjectStore(context.Background(), StorageConfig{
		Provider: "minio", Endpoint: endpoint, Region: "us-east-1",
		AccessKey: os.Getenv("S3_TEST_ACCESS_KEY"), SecretKey: os.Getenv("S3_TEST_SECRET_KEY"), UsePathStyle: true, Bucket: "media",
	})
	if err != nil {
		t.Fatal(err)
	}
	size, err := internal.Size(context.Background(), "uploads/1/a.mp4")
	if err != nil || size != int64(len("video-bytes")) {
		t.Fatalf("Size() = %d, %v", size, err)
	}
	if err := internal.Delete(context.Background(), "uploads/1/a.mp4"); err != nil {
		t.Fatal(err)
	}
	if _, err := internal.Size(context.Background(), "uploads/1/a.mp4"); !errors.Is(err, domain.ErrInvalidUpload) {
		t.Fatalf("Size() of a missing object = %v", err)
	}
}

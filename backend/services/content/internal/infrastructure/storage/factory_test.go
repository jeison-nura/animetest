package storage

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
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
		Region: "us-east-1", AccessKey: "mnglib", SecretKey: "mnglib_dev", UsePathStyle: true, Bucket: "media",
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
}

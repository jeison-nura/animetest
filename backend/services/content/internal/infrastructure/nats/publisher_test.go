package nats

import (
	"context"
	"os"
	"testing"
	"time"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

// Runs against JetStream: TEST_NATS_URL=nats://...
func TestSendingTheSameEventTwiceStoresItOnce(t *testing.T) {
	url := os.Getenv("TEST_NATS_URL")
	if url == "" {
		t.Skip("TEST_NATS_URL not set")
	}
	conn, js, err := Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := EnsureStream(js); err != nil {
		t.Fatal(err)
	}
	before, err := js.StreamInfo("MNGLIB")
	if err != nil {
		t.Fatal(err)
	}

	event := app.Event{ID: time.Now().UnixNano(), Subject: domain.EventSourceReady, Payload: []byte(`{"sourceId":1}`)}
	for range 2 {
		if err := NewPublisher(js).Send(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}

	after, err := js.StreamInfo("MNGLIB")
	if err != nil {
		t.Fatal(err)
	}
	if stored := after.State.Msgs - before.State.Msgs; stored != 1 {
		t.Fatalf("stored %d messages, want 1", stored)
	}
}

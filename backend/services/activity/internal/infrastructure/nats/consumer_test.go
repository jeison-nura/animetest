package nats

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	natsgo "github.com/nats-io/nats.go"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"mnglib/activity/internal/domain"
	"mnglib/activity/internal/infrastructure/postgres"
)

// Needs a migrated database and JetStream: TEST_DATABASE_URL and TEST_NATS_URL.
func TestRepeatedEventsNotifyEachFollowerOnce(t *testing.T) {
	databaseURL, natsURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_NATS_URL")
	if databaseURL == "" || natsURL == "" {
		t.Skip("TEST_DATABASE_URL and TEST_NATS_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := gorm.Open(gormpostgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewRepo(db)

	conn, err := natsgo.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	js, err := conn.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := js.StreamInfo(stream); err != nil {
		if _, err := js.AddStream(&natsgo.StreamConfig{Name: stream, Subjects: []string{"source.>"}}); err != nil {
			t.Fatal(err)
		}
	}

	run := time.Now().UnixNano()
	entry := run % 1_000_000_000
	user := func(name, kind string, status domain.ListStatus) string {
		id := fmt.Sprintf("%s-%d", name, run)
		if err := repo.UpsertListStatus(ctx, id, entry, kind, status); err != nil {
			t.Fatal(err)
		}
		return id
	}
	follower := user("follower", "anime", domain.StatusInProgress)
	dropped := user("dropped", "anime", "dropped")
	reader := user("reader", "manga", domain.StatusInProgress) // a chapter is not their episode

	go Consume(ctx, natsURL, repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	// The consumer only takes what is published after it exists.
	for {
		if _, err := js.ConsumerInfo(stream, consumer); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("consumer never appeared")
		}
		time.Sleep(100 * time.Millisecond)
	}
	publish := func(body string) {
		if _, err := js.Publish("source.approved", []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	event := func(number int) string {
		return fmt.Sprintf(`{"sourceId":1,"entryId":%d,"kind":"episode","number":%d,"version":1}`, entry, number)
	}
	publish("not json") // must not block what follows
	for range 3 {
		publish(event(1))
	}
	publish(event(2))

	numbers := func(userID string) []float64 {
		found, err := repo.ListNotifications(ctx, userID, 50)
		if err != nil {
			t.Fatal(err)
		}
		result := []float64{}
		for _, n := range found {
			result = append(result, n.Number)
		}
		return result
	}
	for len(numbers(follower)) < 2 {
		if ctx.Err() != nil {
			t.Fatalf("notifications = %v", numbers(follower))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := numbers(follower); !slices.Equal(got, []float64{2, 1}) {
		t.Fatalf("newest first, once each: %v", got)
	}
	if len(numbers(dropped)) != 0 || len(numbers(reader)) != 0 {
		t.Fatalf("notified dropped = %v, manga reader = %v", numbers(dropped), numbers(reader))
	}
}

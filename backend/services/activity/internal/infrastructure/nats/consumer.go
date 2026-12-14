// Package nats turns events of other services into activity.
package nats

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	natsgo "github.com/nats-io/nats.go"
)

const (
	// Content creates the stream and emits the event when an admin approves a source.
	stream   = "MNGLIB"
	subject  = "source.approved"
	consumer = "activity-notifications"
	retry    = 5 * time.Second
)

type Notifier interface {
	NotifyAvailable(ctx context.Context, catalogID int64, kind string, number float64) error
}

// Consume creates notifications until ctx ends.
func Consume(ctx context.Context, url string, notifier Notifier, logger *slog.Logger) {
	for ctx.Err() == nil {
		if err := run(ctx, url, notifier, logger); err != nil && ctx.Err() == nil {
			logger.Warn("event consumer stopped, retrying", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(retry):
			}
		}
	}
}

func run(ctx context.Context, url string, notifier Notifier, logger *slog.Logger) error {
	conn, err := natsgo.Connect(url, natsgo.Name("mnglib-activity"), natsgo.MaxReconnects(-1))
	if err != nil {
		return err
	}
	defer conn.Close()
	js, err := conn.JetStream()
	if err != nil {
		return err
	}
	// DeliverNew counts only when the consumer is first created: what was published
	// before this service listened is old news, later restarts resume where they were.
	subscription, err := js.PullSubscribe(subject, consumer, natsgo.BindStream(stream), natsgo.DeliverNew())
	if err != nil {
		return err
	}

	for ctx.Err() == nil {
		messages, err := subscription.Fetch(10, natsgo.MaxWait(time.Second))
		if errors.Is(err, natsgo.ErrTimeout) {
			continue
		}
		if err != nil {
			return err
		}
		for _, message := range messages {
			if err := handle(ctx, message, notifier, logger); err != nil {
				return err
			}
		}
	}
	return nil
}

func handle(ctx context.Context, message *natsgo.Msg, notifier Notifier, logger *slog.Logger) error {
	var event struct {
		EntryID int64   `json:"entryId"`
		Kind    string  `json:"kind"`
		Number  float64 `json:"number"`
	}
	err := json.Unmarshal(message.Data, &event)
	if err != nil || event.EntryID <= 0 || (event.Kind != "episode" && event.Kind != "chapter") {
		// Redelivering a message nobody can read would never end.
		logger.Error("unreadable event", "subject", message.Subject)
		return message.Term()
	}
	if err := notifier.NotifyAvailable(ctx, event.EntryID, event.Kind, event.Number); err != nil {
		logger.Error("notifications not stored", "error", err)
		return message.NakWithDelay(retry)
	}
	return message.Ack()
}

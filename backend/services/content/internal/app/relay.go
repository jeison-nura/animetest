package app

import (
	"context"
	"fmt"
)

const relayBatch = 100

// Event is one stored message waiting to reach the broker.
type Event struct {
	ID      int64
	Subject string
	Payload []byte
}

// Outbox holds the events that repositories write with their changes.
type Outbox interface {
	Pending(ctx context.Context, limit int) ([]Event, error)
	Delete(ctx context.Context, id int64) error
}

// EventSender must drop a repeated Event.ID: a crash before Delete sends it again.
type EventSender interface {
	Send(ctx context.Context, event Event) error
}

// Relay publishes pending events oldest first and stops at the first failure.
func Relay(ctx context.Context, outbox Outbox, sender EventSender) error {
	events, err := outbox.Pending(ctx, relayBatch)
	if err != nil {
		return err
	}
	for _, event := range events {
		if err := sender.Send(ctx, event); err != nil {
			return fmt.Errorf("send event %d: %w", event.ID, err)
		}
		if err := outbox.Delete(ctx, event.ID); err != nil {
			return fmt.Errorf("forget event %d: %w", event.ID, err)
		}
	}
	return nil
}

package nats

import (
	"context"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"

	"mnglib/content/internal/app"
)

type Publisher struct {
	js nats.JetStreamContext
}

func Connect(url string) (*nats.Conn, nats.JetStreamContext, error) {
	conn, err := nats.Connect(url,
		nats.Name("mnglib-content"),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
	)
	if err != nil {
		return nil, nil, err
	}

	js, err := conn.JetStream()
	if err != nil {
		return nil, nil, err
	}

	return conn, js, nil
}

func EnsureStream(js nats.JetStreamContext) error {
	_, err := js.StreamInfo("MNGLIB")
	if err == nil {
		return nil
	}

	_, err = js.AddStream(&nats.StreamConfig{
		Name:      "MNGLIB",
		Subjects:  []string{"transcode.>", "source.>", "activity.>"},
		Retention: nats.LimitsPolicy,
		MaxAge:    7 * 24 * time.Hour,
		Storage:   nats.FileStorage,
	})
	if err != nil {
		return fmt.Errorf("create stream: %w", err)
	}

	return nil
}

func NewPublisher(js nats.JetStreamContext) *Publisher {
	return &Publisher{js: js}
}

var _ app.EventSender = (*Publisher)(nil)

// Send uses the event id as Nats-Msg-Id, so JetStream stores a retried event once
// within its duplicate window (2 minutes by default).
func (p *Publisher) Send(_ context.Context, event app.Event) error {
	ack, err := p.js.PublishMsg(&nats.Msg{Subject: event.Subject, Data: event.Payload},
		nats.MsgId(fmt.Sprintf("content-outbox-%d", event.ID)))
	if err != nil {
		return fmt.Errorf("publish %s: %w", event.Subject, err)
	}
	if ack.Stream == "" {
		return fmt.Errorf("publish %s: no ack stream", event.Subject)
	}
	return nil
}

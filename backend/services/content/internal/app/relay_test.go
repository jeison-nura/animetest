package app

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type fakeOutbox struct {
	events    []Event
	deleteErr error
}

func (f *fakeOutbox) Pending(context.Context, int) ([]Event, error) {
	return slices.Clone(f.events), nil
}

func (f *fakeOutbox) Delete(_ context.Context, id int64) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.events = slices.DeleteFunc(f.events, func(e Event) bool { return e.ID == id })
	return nil
}

// fakeBroker drops a repeated id, as JetStream does inside its duplicate window.
type fakeBroker struct {
	got    []int64
	failOn int64
}

func (f *fakeBroker) Send(_ context.Context, e Event) error {
	if e.ID == f.failOn {
		return errors.New("broker down")
	}
	if !slices.Contains(f.got, e.ID) {
		f.got = append(f.got, e.ID)
	}
	return nil
}

func TestACutRelayNeitherLosesNorRepeatsEvents(t *testing.T) {
	outbox := &fakeOutbox{events: []Event{{ID: 1}, {ID: 2}, {ID: 3}}}
	broker := &fakeBroker{failOn: 2}

	if err := Relay(t.Context(), outbox, broker); err == nil {
		t.Fatal("a failed send must be reported")
	}
	if len(outbox.events) != 2 {
		t.Fatalf("pending after the cut = %v", outbox.events)
	}

	// Sent, but the process dies before forgetting the row.
	broker.failOn = 0
	outbox.deleteErr = errors.New("database down")
	if err := Relay(t.Context(), outbox, broker); err == nil {
		t.Fatal("a failed delete must be reported")
	}

	outbox.deleteErr = nil
	if err := Relay(t.Context(), outbox, broker); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(broker.got, []int64{1, 2, 3}) || len(outbox.events) != 0 {
		t.Fatalf("delivered = %v, pending = %v", broker.got, outbox.events)
	}
}

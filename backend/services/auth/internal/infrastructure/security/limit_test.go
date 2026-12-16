package security

import (
	"context"
	"errors"
	"testing"
	"time"

	"mnglib/auth/internal/domain"
)

func TestHasherRunsABoundedNumberOfHashes(t *testing.T) {
	hasher := NewArgon2Hasher()
	for i := 0; i < maxConcurrentHashes; i++ {
		hasher.slots <- struct{}{}
	}

	hasher.wait = 50 * time.Millisecond
	if _, err := hasher.Hash(context.Background(), "secret123"); !errors.Is(err, domain.ErrBusy) {
		t.Fatalf("with every slot taken: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	hasher.wait = time.Hour
	if _, err := hasher.Verify(cancelled, "secret123", "argon2id$v=19$m=64,t=1,p=1$c2FsdA$aGFzaA"); !errors.Is(err, context.Canceled) {
		t.Fatalf("with the client gone: %v", err)
	}

	<-hasher.slots
	encoded, err := hasher.Hash(context.Background(), "secret123")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := hasher.Verify(context.Background(), "secret123", encoded); !ok || err != nil {
		t.Fatalf("Verify() = %v, %v", ok, err)
	}
}

func TestVerifyWithoutAnAccountStillDoesTheWork(t *testing.T) {
	hasher := NewArgon2Hasher()
	if ok, err := hasher.Verify(context.Background(), "secret123", ""); ok || err != nil {
		t.Fatalf("Verify() = %v, %v", ok, err)
	}
	for i := 0; i < maxConcurrentHashes; i++ {
		hasher.slots <- struct{}{}
	}
	hasher.wait = 50 * time.Millisecond
	if _, err := hasher.Verify(context.Background(), "secret123", ""); !errors.Is(err, domain.ErrBusy) {
		t.Fatalf("no hashing was attempted: %v", err)
	}
}

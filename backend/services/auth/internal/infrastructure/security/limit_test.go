package security

import (
	"testing"
	"time"
)

func TestHasherRunsABoundedNumberOfHashes(t *testing.T) {
	hasher := NewArgon2Hasher()
	for i := 0; i < maxConcurrentHashes; i++ {
		hasher.slots <- struct{}{}
	}
	done := make(chan struct{})
	go func() {
		if _, err := hasher.Hash("secret123"); err != nil {
			t.Error(err)
		}
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("hash ran while every slot was taken")
	case <-time.After(100 * time.Millisecond):
	}
	<-hasher.slots
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("hash did not run after a slot was freed")
	}
}

package broker

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryRetriesUntilSuccess(t *testing.T) {
	m := NewMemory()
	m.RetryDelay = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var attempts atomic.Int32
	done := make(chan struct{})
	_ = m.Consume(ctx, "job", "c", func(context.Context, []byte) error {
		if attempts.Add(1) < 3 {
			return errors.New("falha transitória")
		}
		close(done)
		return nil
	})
	_ = m.Publish(ctx, "job", []byte("x"))
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("mensagem não foi reentregue")
	}
	if attempts.Load() != 3 {
		t.Fatalf("esperava 3 tentativas, veio %d", attempts.Load())
	}
}

func TestMemoryGivesUpAfterMaxDeliver(t *testing.T) {
	m := NewMemory()
	m.RetryDelay = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	var attempts atomic.Int32
	_ = m.Consume(ctx, "job", "c", func(context.Context, []byte) error {
		attempts.Add(1)
		return errors.New("sempre falha")
	})
	_ = m.Publish(ctx, "job", []byte("x"))
	time.Sleep(100 * time.Millisecond)
	cancel()
	m.wg.Wait()
	if attempts.Load() != MaxDeliver {
		t.Fatalf("esperava %d tentativas, veio %d", MaxDeliver, attempts.Load())
	}
}

func TestMatches(t *testing.T) {
	cases := []struct {
		p, s string
		ok   bool
	}{
		{"progress.>", "progress.abc", true},
		{"progress.>", "progress", false},
		{"progress.*", "progress.abc", true},
		{"progress.abc", "progress.abd", false},
		{"contract.uploaded", "contract.uploaded", true},
	}
	for _, c := range cases {
		if matches(c.p, c.s) != c.ok {
			t.Errorf("matches(%q,%q) != %v", c.p, c.s, c.ok)
		}
	}
}

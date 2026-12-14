package store

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/governance"
)

func TestAdvanceIsCompareAndSwap(t *testing.T) {
	s := NewMemory()
	ctx := context.Background()
	_ = s.CreateContract(ctx, &domain.Contract{ID: "c1", Status: domain.StatusReceived})

	// 20 entregas da mesma mensagem ao mesmo tempo: só uma avança
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Advance(ctx, "c1", domain.StatusReceived, domain.StatusSanitized, nil); err == nil {
				ok.Add(1)
			} else if !errors.Is(err, ErrStale) {
				t.Errorf("erro inesperado: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("esperava 1 avanço, vieram %d", ok.Load())
	}
}

func TestAdvanceRejectsSkippingHITL(t *testing.T) {
	s := NewMemory()
	ctx := context.Background()
	_ = s.CreateContract(ctx, &domain.Contract{ID: "c1", Status: domain.StatusClassified})
	_, err := s.Advance(ctx, "c1", domain.StatusClassified, domain.StatusApproved, nil)
	var inv domain.ErrInvalidTransition
	if !errors.As(err, &inv) {
		t.Fatalf("aprovar sem passar pela fila humana deveria falhar, veio %v", err)
	}
}

func TestAuditChainVerifies(t *testing.T) {
	s := NewMemory()
	ctx := context.Background()
	for _, a := range []string{"uploaded", "sanitized", "approved"} {
		if _, err := s.AppendAudit(ctx, "c1", "test", a, "{}"); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := s.Audit(ctx, "c1")
	if governance.Verify(entries) != -1 {
		t.Fatal("trilha gravada pelo store não verifica")
	}
}

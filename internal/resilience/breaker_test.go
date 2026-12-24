package resilience

import (
	"testing"
	"time"
)

func TestBreakerTransitionsDeterministically(t *testing.T) {
	current := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	var transitions []string

	b := NewBreaker("partner-flaky", 5, 15*time.Second, 2, func(partner string, from, to State) {
		transitions = append(transitions, from.String()+"->"+to.String())
	})
	b.now = func() time.Time { return current }

	// 4 falhas: ainda fechado
	for i := 0; i < 4; i++ {
		if err := b.Allow(); err != nil {
			t.Fatalf("expected allow in closed state, got %v", err)
		}
		b.RecordFailure()
	}
	if b.State() != StateClosed {
		t.Fatalf("expected closed, got %s", b.State())
	}

	// 5a falha: abre
	if err := b.Allow(); err != nil {
		t.Fatalf("expected allow before threshold, got %v", err)
	}
	b.RecordFailure()
	if b.State() != StateOpen {
		t.Fatalf("expected open, got %s", b.State())
	}

	// Enquanto aberto: bloqueia sem chamar parceira
	if err := b.Allow(); err != ErrCircuitOpen {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}

	// Avança relógio além da janela de abertura: half-open
	current = current.Add(16 * time.Second)
	if err := b.Allow(); err != nil {
		t.Fatalf("expected allow on half-open transition, got %v", err)
	}
	if b.State() != StateHalfOpen {
		t.Fatalf("expected half-open, got %s", b.State())
	}

	// 2 sucessos no half-open: fecha
	b.RecordSuccess()
	if err := b.Allow(); err != nil {
		t.Fatalf("expected second probe allowed, got %v", err)
	}
	b.RecordSuccess()
	if b.State() != StateClosed {
		t.Fatalf("expected closed after probes, got %s", b.State())
	}

	if len(transitions) != 3 || transitions[0] != "closed->open" || transitions[1] != "open->half-open" || transitions[2] != "half-open->closed" {
		t.Fatalf("unexpected transitions: %v", transitions)
	}
}

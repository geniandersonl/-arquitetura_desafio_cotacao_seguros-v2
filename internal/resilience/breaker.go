package resilience

import (
	"errors"
	"sync"
	"time"
)

type State int

const (
	StateClosed State = iota
	StateOpen
	StateHalfOpen
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

var ErrCircuitOpen = errors.New("circuit breaker is open")

type TransitionHook func(partner string, from, to State)

type Breaker struct {
	mu               sync.Mutex
	partner          string
	state            State
	failures         int
	halfOpenInFlight int
	halfOpenSuccess  int
	openedAt         time.Time

	failureThreshold int
	openTimeout      time.Duration
	halfOpenMax      int
	now              func() time.Time
	onTransition     TransitionHook
}

func NewBreaker(
	partner string,
	failureThreshold int,
	openTimeout time.Duration,
	halfOpenMax int,
	onTransition TransitionHook,
) *Breaker {
	if failureThreshold <= 0 {
		failureThreshold = 5
	}
	if openTimeout <= 0 {
		openTimeout = 15 * time.Second
	}
	if halfOpenMax <= 0 {
		halfOpenMax = 2
	}
	return &Breaker{
		partner:          partner,
		state:            StateClosed,
		failureThreshold: failureThreshold,
		openTimeout:      openTimeout,
		halfOpenMax:      halfOpenMax,
		now:              time.Now,
		onTransition:     onTransition,
	}
}

func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

func (b *Breaker) Allow() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case StateClosed:
		return nil
	case StateOpen:
		if b.now().Sub(b.openedAt) >= b.openTimeout {
			b.transitionLocked(StateHalfOpen)
			b.halfOpenInFlight = 1
			b.halfOpenSuccess = 0
			return nil
		}
		return ErrCircuitOpen
	case StateHalfOpen:
		if b.halfOpenInFlight >= b.halfOpenMax {
			return ErrCircuitOpen
		}
		b.halfOpenInFlight++
		return nil
	default:
		return ErrCircuitOpen
	}
}

func (b *Breaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case StateClosed:
		b.failures = 0
	case StateHalfOpen:
		b.halfOpenSuccess++
		if b.halfOpenSuccess >= b.halfOpenMax {
			b.failures = 0
			b.halfOpenInFlight = 0
			b.halfOpenSuccess = 0
			b.transitionLocked(StateClosed)
		}
	}
}

func (b *Breaker) RecordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case StateClosed:
		b.failures++
		if b.failures >= b.failureThreshold {
			b.openedAt = b.now()
			b.transitionLocked(StateOpen)
		}
	case StateHalfOpen:
		b.halfOpenInFlight = 0
		b.halfOpenSuccess = 0
		b.openedAt = b.now()
		b.transitionLocked(StateOpen)
	}
}

func (b *Breaker) transitionLocked(to State) {
	if b.state == to {
		return
	}
	from := b.state
	b.state = to
	if b.onTransition != nil {
		b.onTransition(b.partner, from, to)
	}
}

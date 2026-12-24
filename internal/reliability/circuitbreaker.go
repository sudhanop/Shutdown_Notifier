package reliability

import (
	"fmt"
	"sync"
	"time"
)

// State of the circuit breaker.
type State int

const (
	StateClosed   State = iota // requests pass through
	StateOpen                  // requests fail fast
	StateHalfOpen              // trial request allowed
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

// Config for the circuit breaker.
type Config struct {
	// Max failures before opening the circuit.
	MaxFailures int
	// How long to stay open before trying half-open.
	ResetTimeout time.Duration
	// Number of successful half-open requests to close the circuit.
	HalfOpenMaxRequests int
}

// CircuitBreaker wraps a function call with circuit-breaker logic.
type CircuitBreaker struct {
	mu            sync.Mutex
	state         State
	failures      int
	lastFailure   time.Time
	halfOpenReqs  int
	maxFailures   int
	resetTimeout  time.Duration
	halfOpenMax   int
	name          string
	onStateChange func(from, to State)
}

// New creates a CircuitBreaker.
func New(name string, cfg Config) *CircuitBreaker {
	return &CircuitBreaker{
		name:         name,
		state:        StateClosed,
		maxFailures:  cfg.MaxFailures,
		resetTimeout: cfg.ResetTimeout,
		halfOpenMax:  cfg.HalfOpenMaxRequests,
	}
}

// OnStateChange sets a callback for state transitions.
func (cb *CircuitBreaker) OnStateChange(fn func(from, to State)) {
	cb.mu.Lock()
	cb.onStateChange = fn
	cb.mu.Unlock()
}

// State returns the current state (thread-safe).
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// Stats returns current breaker stats.
func (cb *CircuitBreaker) Stats() (state State, failures int, lastFailure time.Time) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state, cb.failures, cb.lastFailure
}

// Execute runs f with circuit-breaker protection. If the circuit is open it
// returns ErrOpen immediately without calling f.
func (cb *CircuitBreaker) Execute(f func() error) error {
	cb.mu.Lock()

	// Check if we should transition from open to half-open.
	if cb.state == StateOpen {
		if time.Since(cb.lastFailure) >= cb.resetTimeout {
			cb.transition(StateHalfOpen)
			cb.halfOpenReqs = 0
		} else {
			cb.mu.Unlock()
			return fmt.Errorf("%s: circuit open", cb.name)
		}
	}

	if cb.state == StateHalfOpen && cb.halfOpenReqs >= cb.halfOpenMax {
		cb.mu.Unlock()
		return fmt.Errorf("%s: circuit half-open at capacity", cb.name)
	}

	if cb.state == StateHalfOpen {
		cb.halfOpenReqs++
	}

	cb.mu.Unlock()

	err := f()

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.onFailure()
		return err
	}
	cb.onSuccess()
	return nil
}

func (cb *CircuitBreaker) onSuccess() {
	switch cb.state {
	case StateHalfOpen:
		cb.halfOpenReqs--
		if cb.halfOpenReqs <= 0 {
			cb.transition(StateClosed)
			cb.failures = 0
		}
	case StateClosed:
		cb.failures = 0
	}
}

func (cb *CircuitBreaker) onFailure() {
	cb.failures++
	cb.lastFailure = time.Now()
	if cb.state == StateHalfOpen {
		cb.transition(StateOpen)
		return
	}
	if cb.failures >= cb.maxFailures {
		cb.transition(StateOpen)
	}
}

func (cb *CircuitBreaker) transition(to State) {
	from := cb.state
	if from == to {
		return
	}
	cb.state = to
	cb.mu.Unlock()
	if cb.onStateChange != nil {
		cb.onStateChange(from, to)
	}
	cb.mu.Lock()
}

var ErrOpen = fmt.Errorf("circuit breaker open")

package circuitbreaker

import (
	"errors"
	"sync"
	"time"
)

var ErrOpen = errors.New("circuit breaker is open")

type state int

const (
	closed state = iota
	open
	halfOpen
)

type Breaker struct {
	mu            sync.Mutex
	state         state
	failures      []time.Time
	head          int
	count         int
	period        time.Duration
	maxFailures   int
	timeout       time.Duration
	openedAt      time.Time
	halfOpenCalls int
	trialsStarted int
	trialsOK      int
}

func New(period time.Duration, maxFailures int, timeout time.Duration, halfOpenCalls int) *Breaker {
	return &Breaker{
		period:        period,
		maxFailures:   maxFailures,
		failures:      make([]time.Time, maxFailures+1),
		timeout:       timeout,
		halfOpenCalls: halfOpenCalls,
	}
}

func (b *Breaker) Execute(fn func() error) error {
	if !b.allow() {
		return ErrOpen
	}
	err := fn()
	b.record(err == nil)
	return err
}

func (b *Breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.state == open && time.Since(b.openedAt) >= b.timeout {
		b.state = halfOpen
		b.trialsStarted = 0
		b.trialsOK = 0
	}

	switch b.state {
	case closed:
		return true
	case halfOpen:
		if b.trialsStarted < b.halfOpenCalls {
			b.trialsStarted++
			return true
		}
	}
	return false
}

func (b *Breaker) record(success bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now()
	switch b.state {
	case halfOpen:
		if !success {
			b.trip(now)
			return
		}
		b.trialsOK++
		if b.trialsOK == b.halfOpenCalls {
			b.reset()
		}
	case closed:
		if success {
			return
		}
		if b.pushFailure(now) {
			b.trip(now)
		}
	}
}

func (b *Breaker) pushFailure(now time.Time) bool {
	size := len(b.failures)
	b.failures[b.head] = now
	b.head = (b.head + 1) % size
	if b.count < size {
		b.count++
		if b.count < size {
			return false
		}
	}
	oldest := b.failures[b.head]
	return !oldest.Before(now.Add(-b.period))
}

func (b *Breaker) trip(now time.Time) {
	b.state = open
	b.openedAt = now
}

func (b *Breaker) reset() {
	b.state = closed
	b.head = 0
	b.count = 0
}

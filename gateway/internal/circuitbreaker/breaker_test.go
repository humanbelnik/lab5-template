package circuitbreaker

import (
	"errors"
	"testing"
	"time"
)

var errFail = errors.New("fail")

func fail() error { return errFail }
func ok() error   { return nil }

func newTest(period time.Duration, maxFailures int, timeout time.Duration, halfOpen int) *Breaker {
	return New(period, maxFailures, timeout, halfOpen)
}

func TestBreakerOpensWhenMoreThanNFailuresInPeriod(t *testing.T) {
	b := newTest(time.Minute, 2, time.Hour, 1)
	calls := 0
	for i := 0; i < 2; i++ {
		_ = b.Execute(func() error { calls++; return errFail })
	}
	// ровно N неудач — ещё замкнут
	if err := b.Execute(func() error { calls++; return errFail }); !errors.Is(err, errFail) {
		t.Fatalf("expected errFail, got %v", err)
	}
	// N+1 неудача — разомкнулся
	if err := b.Execute(func() error { calls++; return errFail }); !errors.Is(err, ErrOpen) {
		t.Fatalf("expected ErrOpen, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 calls, got %d", calls)
	}
}

func TestBreakerForgetsFailuresOlderThanPeriod(t *testing.T) {
	b := newTest(50*time.Millisecond, 2, time.Hour, 1)
	_ = b.Execute(fail)
	_ = b.Execute(fail)
	time.Sleep(70 * time.Millisecond)
	_ = b.Execute(fail)
	_ = b.Execute(fail)
	if err := b.Execute(ok); errors.Is(err, ErrOpen) {
		t.Fatalf("breaker must stay closed, old failures left the period")
	}
}

func TestBreakerSuccessesDoNotHideFailuresInPeriod(t *testing.T) {
	b := newTest(time.Minute, 2, time.Hour, 1)
	for _, f := range []func() error{fail, ok, fail, ok, fail} {
		_ = b.Execute(f)
	}
	if err := b.Execute(ok); !errors.Is(err, ErrOpen) {
		t.Fatalf("expected ErrOpen, got %v", err)
	}
}

func TestBreakerStoresOnlyFailureTimestamps(t *testing.T) {
	b := newTest(time.Minute, 5, time.Hour, 1)
	_ = b.Execute(fail)
	_ = b.Execute(ok)
	_ = b.Execute(fail)
	if b.count != 2 || b.failures[1].Before(b.failures[0]) {
		t.Fatalf("unexpected failures: count=%d %+v", b.count, b.failures)
	}
}

func TestBreakerHalfOpenClosesAfterSuccessfulTrials(t *testing.T) {
	b := newTest(time.Minute, 1, 20*time.Millisecond, 2)
	_ = b.Execute(fail)
	_ = b.Execute(fail)
	if err := b.Execute(ok); !errors.Is(err, ErrOpen) {
		t.Fatalf("expected ErrOpen, got %v", err)
	}

	time.Sleep(30 * time.Millisecond)
	if err := b.Execute(ok); err != nil {
		t.Fatalf("expected trial to pass, got %v", err)
	}
	if b.state != halfOpen {
		t.Fatalf("expected half-open after first trial")
	}
	if err := b.Execute(ok); err != nil {
		t.Fatalf("expected trial to pass, got %v", err)
	}
	if b.state != closed || b.count != 0 {
		t.Fatalf("expected closed with reset statistics")
	}
}

func TestBreakerHalfOpenLimitsTrialCalls(t *testing.T) {
	b := newTest(time.Minute, 1, 20*time.Millisecond, 1)
	_ = b.Execute(fail)
	_ = b.Execute(fail)

	time.Sleep(30 * time.Millisecond)
	if !b.allow() {
		t.Fatalf("expected first trial to be allowed")
	}
	if b.allow() {
		t.Fatalf("expected second concurrent trial to be rejected")
	}
}

func TestBreakerReopensWhenTrialFails(t *testing.T) {
	b := newTest(time.Minute, 1, 20*time.Millisecond, 2)
	_ = b.Execute(fail)
	_ = b.Execute(fail)

	time.Sleep(30 * time.Millisecond)
	if err := b.Execute(fail); !errors.Is(err, errFail) {
		t.Fatalf("expected trial error, got %v", err)
	}
	if err := b.Execute(ok); !errors.Is(err, ErrOpen) {
		t.Fatalf("expected ErrOpen, got %v", err)
	}
}

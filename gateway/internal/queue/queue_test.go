package queue

import (
	"errors"
	"testing"
	"time"
)

func TestProcessRetriesFailedTasks(t *testing.T) {
	q := New(time.Second)
	attempts := 0
	q.Push(func() error {
		attempts++
		if attempts < 3 {
			return errors.New("unavailable")
		}
		return nil
	})

	q.Process()
	q.Process()
	if q.Len() != 1 {
		t.Fatalf("expected 1 pending task, got %d", q.Len())
	}
	q.Process()
	if q.Len() != 0 {
		t.Fatalf("expected empty queue, got %d", q.Len())
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
}

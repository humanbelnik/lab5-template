package queue

import (
	"sync"
	"time"
)

type Task func() error

type Queue struct {
	mu       sync.Mutex
	tasks    []Task
	interval time.Duration
}

func New(interval time.Duration) *Queue {
	return &Queue{interval: interval}
}

func (q *Queue) Push(task Task) {
	q.mu.Lock()
	q.tasks = append(q.tasks, task)
	q.mu.Unlock()
}

func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.tasks)
}

func (q *Queue) Run() {
	for {
		time.Sleep(q.interval)
		q.Process()
	}
}

func (q *Queue) Process() {
	q.mu.Lock()
	pending := q.tasks
	q.tasks = nil
	q.mu.Unlock()

	var failed []Task
	for _, task := range pending {
		if err := task(); err != nil {
			failed = append(failed, task)
		}
	}

	if len(failed) > 0 {
		q.mu.Lock()
		q.tasks = append(failed, q.tasks...)
		q.mu.Unlock()
	}
}

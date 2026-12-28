package pool

import (
	"log"
	"runtime"
	"sync"
)

// worker represents a single worker in the pool. It is responsible for receiving tasks,
// executing them, and handling the results.
type worker[T any] struct {
	id        int
	done      *sync.WaitGroup
	readyPool chan chan Task[T]
	work      chan Task[T]
	quit      chan struct{}
	stopOnce  sync.Once
	callback  func(T)
}

// NewWorker creates and returns a new worker instance.
func NewWorker[T any](id int, readyPool chan chan Task[T], done *sync.WaitGroup) *worker[T] {
	return &worker[T]{
		id:        id,
		done:      done,
		readyPool: readyPool,
		work:      make(chan Task[T]),
		quit:      make(chan struct{}),
	}
}

// Process executes a given task. It includes panic recovery to ensure the worker
// does not crash unexpectedly. If a callback is provided, it is invoked with the task's result.
func (w *worker[T]) Process(task Task[T]) {
	defer func() {
		if r := recover(); r != nil {
			const size = 64 << 10
			buf := make([]byte, size)
			buf = buf[:runtime.Stack(buf, false)]
			log.Printf("panic in worker %d processing task: %v\n%s\n", w.id, r, buf)
		}
	}()
	result := task.Run()

	if w.callback != nil {
		go w.callback(result)
	}
}

// Start begins the worker's main loop in a new goroutine. The worker registers itself
// with the ready pool and waits for tasks to be assigned. It can be stopped via the quit channel.
func (w *worker[T]) Start(callback func(T)) {
	w.callback = callback
	w.done.Add(1)
	go func() {
		defer w.done.Done()

		for {
			select {
			case w.readyPool <- w.work:
			case <-w.quit:
				return
			}
			select {
			case task := <-w.work:
				w.Process(task)
			case <-w.quit:
				return
			}
		}
	}()
}

// Stop signals the worker to stop its processing loop. It is safe to call multiple times.
func (w *worker[T]) Stop() {
	w.stopOnce.Do(func() {
		close(w.quit)
	})
}

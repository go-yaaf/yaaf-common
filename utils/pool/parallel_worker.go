package pool

import (
	"log"
	"runtime"
	"sync"
)

// parallelWorker represents a single worker in a parallel processing pool.
// It is responsible for receiving items and applying a processor function to them.
type parallelWorker[T any] struct {
	id        int
	done      *sync.WaitGroup
	readyPool chan chan T
	work      chan T
	quit      chan struct{}
	stopOnce  sync.Once
	processor func(T)
}

func newParallelWorker[T any](id int, readyPool chan chan T, done *sync.WaitGroup) *parallelWorker[T] {
	return &parallelWorker[T]{
		id:        id,
		done:      done,
		readyPool: readyPool,
		work:      make(chan T),
		quit:      make(chan struct{}),
	}
}

// Start begins the worker's main loop in a new goroutine. The worker registers itself
// with the ready pool and waits for items to be assigned. It can be stopped via the quit channel.
func (w *parallelWorker[T]) Start(processor func(T)) {
	w.processor = processor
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
			case item := <-w.work:
				w.process(item)
			case <-w.quit:
				return
			}
		}
	}()
}

// process applies the processor function to a given item.
// It includes panic recovery to ensure the worker does not crash.
func (w *parallelWorker[T]) process(item T) {
	defer func() {
		if r := recover(); r != nil {
			const size = 64 << 10
			buf := make([]byte, size)
			buf = buf[:runtime.Stack(buf, false)]
			log.Printf("panic in parallel worker %d processing item: %v\n%s\n", w.id, r, buf)
		}
	}()
	w.processor(item)
}

// Stop signals the worker to stop its processing loop. It is safe to call multiple times.
func (w *parallelWorker[T]) Stop() {
	w.stopOnce.Do(func() {
		close(w.quit)
	})
}

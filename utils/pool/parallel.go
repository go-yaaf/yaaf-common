package pool

import (
	"fmt"
	"sync"
	"time"
)

// Parallel provides a mechanism to process multiple items in parallel using a fixed number of workers,
// each applying the same processing function.
type Parallel[T any] struct {
	mu                sync.Mutex
	singleJob         chan T
	queuedJob         chan T
	readyPool         chan chan T
	workers           []*parallelWorker[T]
	maxWorkers        int
	dispatcherStopped *sync.WaitGroup
	workersStopped    *sync.WaitGroup
	quit              chan bool
	stopped           bool
}

// NewParallel creates and returns a new Parallel instance.
func NewParallel[T any](maxWorkers int, capacity int) *Parallel[T] {
	if maxWorkers <= 0 {
		maxWorkers = 1
	}
	if capacity <= 0 {
		capacity = 100
	}

	return &Parallel[T]{
		singleJob:         make(chan T),
		queuedJob:         make(chan T, capacity),
		readyPool:         make(chan chan T, maxWorkers),
		dispatcherStopped: &sync.WaitGroup{},
		workersStopped:    &sync.WaitGroup{},
		quit:              make(chan bool),
		maxWorkers:        maxWorkers,
	}
}

// Start initializes and starts the parallel processing pool. It creates the workers
// and starts the dispatcher to distribute items to them.
func (p *Parallel[T]) Start(processor func(T)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.workers) > 0 {
		return fmt.Errorf("parallel pool already started")
	}

	p.workers = make([]*parallelWorker[T], p.maxWorkers)
	for i := 0; i < p.maxWorkers; i++ {
		p.workers[i] = newParallelWorker[T](i+1, p.readyPool, p.workersStopped)
		p.workers[i].Start(processor)
	}

	p.dispatcherStopped.Add(1)
	go p.dispatch()
	return nil
}

// WaitAll blocks until all submitted items have been processed and the pool is stopped.
func (p *Parallel[T]) WaitAll() {
	p.mu.Lock()
	if len(p.workers) == 0 || p.stopped {
		p.mu.Unlock()
		return
	}
	p.stopped = true
	p.mu.Unlock()

	p.quit <- true
	p.dispatcherStopped.Wait()
}

// dispatch is the main loop for the dispatcher. It waits for items to be submitted
// and assigns them to available workers.
func (p *Parallel[T]) dispatch() {
	defer p.dispatcherStopped.Done()

	for {
		select {
		case item := <-p.singleJob:
			workerChannel := <-p.readyPool
			workerChannel <- item
		case item := <-p.queuedJob:
			workerChannel := <-p.readyPool
			workerChannel <- item
		case <-p.quit:
			for _, w := range p.workers {
				w.Stop()
			}
			p.workersStopped.Wait()
			return
		}
	}
}

// Submit adds an item to be processed. This method will block until a worker is available.
func (p *Parallel[T]) Submit(item T) {
	p.singleJob <- item
}

// Enqueue adds an item to the buffered queue to be processed. This method is non-blocking
// and will return `false` if the queue is full.
func (p *Parallel[T]) Enqueue(item T) bool {
	select {
	case p.queuedJob <- item:
		return true
	default:
		return false
	}
}

// EnqueueWithTimeout adds an item to the buffered queue with a timeout.
// It will wait for the specified duration for space to become available.
func (p *Parallel[T]) EnqueueWithTimeout(item T, timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = 1 * time.Second
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case p.queuedJob <- item:
		return true
	case <-timer.C:
		return false
	}
}

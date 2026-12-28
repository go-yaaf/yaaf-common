// Package collections provides a thread-safe implementation of a FIFO (First-In, First-Out) queue data structure.
package collections

import (
	"sync"
)

// Queue defines the interface for a generic, thread-safe queue.
//
// Type Parameters:
//
//	T: The type of the items stored in the queue.
type Queue[T any] interface {
	// Push adds an item to the end of the queue.
	Push(v T)

	// Pop removes and returns the item from the front of the queue.
	// It also returns a boolean indicating if an item was successfully popped.
	Pop() (T, bool)

	// Length returns the number of items in the queue.
	Length() int
}

// defaultQueue is the default implementation of the Queue interface.
// It uses a growable ring buffer protected by a mutex for O(1) amortized Push/Pop
// without retaining references to popped elements.
type defaultQueue[T any] struct {
	sync.Mutex
	buf   []T
	head  int
	count int
}

// NewQueue creates and returns a new instance of a generic, thread-safe queue.
func NewQueue[T any]() Queue[T] {
	return &defaultQueue[T]{}
}

// Push adds an item to the end of the queue in a thread-safe manner.
func (q *defaultQueue[T]) Push(v T) {
	q.Lock()
	defer q.Unlock()

	if q.count == len(q.buf) {
		q.grow()
	}
	tail := (q.head + q.count) % len(q.buf)
	q.buf[tail] = v
	q.count++
}

// Pop removes and returns the item from the front of the queue in a thread-safe manner.
// If the queue is empty, it returns the zero value for the type and false.
func (q *defaultQueue[T]) Pop() (T, bool) {
	q.Lock()
	defer q.Unlock()

	var zero T
	if q.count == 0 {
		return zero, false
	}

	v := q.buf[q.head]
	q.buf[q.head] = zero
	q.head = (q.head + 1) % len(q.buf)
	q.count--
	if q.count == 0 {
		q.head = 0
		if len(q.buf) > 64 {
			q.buf = nil
		}
	}
	return v, true
}

// Length returns the number of items in the queue in a thread-safe manner.
func (q *defaultQueue[T]) Length() int {
	q.Lock()
	defer q.Unlock()
	return q.count
}

func (q *defaultQueue[T]) grow() {
	newCap := len(q.buf) * 2
	if newCap == 0 {
		newCap = 8
	}
	newBuf := make([]T, newCap)
	n := copy(newBuf, q.buf[q.head:])
	copy(newBuf[n:], q.buf[:q.head])
	q.buf = newBuf
	q.head = 0
}

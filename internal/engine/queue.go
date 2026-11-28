package engine

import "sync/atomic"

// Command runs on the audio thread at the start of a block. It must not
// allocate, lock, or do I/O; build anything heavy before sending it.
type Command func(e *Engine)

// queue is a fixed-size single-producer single-consumer ring.
type queue struct {
	buf  [256]Command
	head atomic.Uint64 // next slot to read (consumer)
	tail atomic.Uint64 // next slot to write (producer)
}

func (q *queue) push(c Command) bool {
	t := q.tail.Load()
	if t-q.head.Load() == uint64(len(q.buf)) {
		return false
	}
	q.buf[t%uint64(len(q.buf))] = c
	q.tail.Store(t + 1)
	return true
}

func (q *queue) pop() (Command, bool) {
	h := q.head.Load()
	if h == q.tail.Load() {
		return nil, false
	}
	i := h % uint64(len(q.buf))
	c := q.buf[i]
	q.buf[i] = nil
	q.head.Store(h + 1)
	return c, true
}

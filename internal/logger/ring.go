package logger

import "sync"

type RingBuffer struct {
	mu     sync.RWMutex
	buf    []LogEntry
	size   int
	head   int
	count  int
	subs   []chan LogEntry
	subsMu sync.RWMutex
}

func NewRingBuffer(size int) *RingBuffer {
	if size < 1 {
		size = 1
	}
	return &RingBuffer{
		buf:  make([]LogEntry, size),
		size: size,
	}
}

func (rb *RingBuffer) Push(entry LogEntry) {
	rb.mu.Lock()
	rb.buf[rb.head] = entry
	rb.head = (rb.head + 1) % rb.size
	if rb.count < rb.size {
		rb.count++
	}
	rb.mu.Unlock()

	rb.subsMu.RLock()
	for _, ch := range rb.subs {
		select {
		case ch <- entry:
		default:
		}
	}
	rb.subsMu.RUnlock()
}

func (rb *RingBuffer) All() []LogEntry {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	result := make([]LogEntry, rb.count)
	for i := 0; i < rb.count; i++ {
		idx := (rb.head - rb.count + i + rb.size) % rb.size
		result[i] = rb.buf[idx]
	}
	return result
}

func (rb *RingBuffer) Subscribe() chan LogEntry {
	ch := make(chan LogEntry, 64)
	rb.subsMu.Lock()
	rb.subs = append(rb.subs, ch)
	rb.subsMu.Unlock()
	return ch
}

func (rb *RingBuffer) Unsubscribe(ch chan LogEntry) {
	rb.subsMu.Lock()
	for i, s := range rb.subs {
		if s == ch {
			rb.subs = append(rb.subs[:i], rb.subs[i+1:]...)
			break
		}
	}
	rb.subsMu.Unlock()
	close(ch)
}

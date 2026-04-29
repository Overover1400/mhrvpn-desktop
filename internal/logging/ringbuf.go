package logging

import (
	"sync"
	"time"
)

// Entry is a single log line for UI consumption.
type Entry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// RingBuffer is a fixed-size circular buffer of recent log entries.
// Subscribers receive new entries on a non-blocking channel; if the
// channel is full, the entry is dropped (we never block the logger).
type RingBuffer struct {
	mu      sync.RWMutex
	entries []Entry
	head    int
	full    bool
	subs    map[chan Entry]struct{}
	cap     int
}

// Ring is the global log ring buffer.
var Ring = NewRingBuffer(2000)

// NewRingBuffer creates a ring buffer of the given capacity.
func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = 1000
	}
	return &RingBuffer{
		entries: make([]Entry, capacity),
		cap:     capacity,
		subs:    make(map[chan Entry]struct{}),
	}
}

// Push appends an entry and notifies subscribers.
func (r *RingBuffer) Push(e Entry) {
	r.mu.Lock()
	r.entries[r.head] = e
	r.head = (r.head + 1) % r.cap
	if r.head == 0 {
		r.full = true
	}
	subs := make([]chan Entry, 0, len(r.subs))
	for c := range r.subs {
		subs = append(subs, c)
	}
	r.mu.Unlock()

	for _, c := range subs {
		select {
		case c <- e:
		default:
			// Drop on slow subscriber.
		}
	}
}

// Snapshot returns all currently buffered entries in order.
func (r *RingBuffer) Snapshot() []Entry {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if !r.full {
		out := make([]Entry, r.head)
		copy(out, r.entries[:r.head])
		return out
	}
	out := make([]Entry, r.cap)
	copy(out, r.entries[r.head:])
	copy(out[r.cap-r.head:], r.entries[:r.head])
	return out
}

// Subscribe returns a channel that receives new entries until Unsubscribe
// is called. Buffer size is small; missed events are acceptable for UI.
func (r *RingBuffer) Subscribe() chan Entry {
	c := make(chan Entry, 64)
	r.mu.Lock()
	r.subs[c] = struct{}{}
	r.mu.Unlock()
	return c
}

// Unsubscribe stops delivery to c and closes it.
func (r *RingBuffer) Unsubscribe(c chan Entry) {
	r.mu.Lock()
	if _, ok := r.subs[c]; ok {
		delete(r.subs, c)
		close(c)
	}
	r.mu.Unlock()
}

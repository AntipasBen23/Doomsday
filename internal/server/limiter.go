package server

import (
	"sync"
	"time"
)

// limiter allows max events per key in any window.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	seen   map[string][]time.Time
	now    func() time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, seen: map[string][]time.Time{}, now: time.Now}
}

// take records an event and returns zero, or returns how long the key must wait.
func (l *limiter) take(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, times := range l.seen {
		if now.Sub(times[len(times)-1]) >= l.window {
			delete(l.seen, k)
		}
	}
	times := l.seen[key]
	for len(times) > 0 && now.Sub(times[0]) >= l.window {
		times = times[1:]
	}
	if len(times) >= l.max {
		return l.window - now.Sub(times[0])
	}
	l.seen[key] = append(times, now)
	return 0
}

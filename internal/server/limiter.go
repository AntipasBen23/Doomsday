package server

import (
	"sync"
	"time"
)

// rule allows max events in any window.
type rule struct {
	max    int
	window time.Duration
}

// limiter applies every rule to each key.
type limiter struct {
	mu    sync.Mutex
	rules []rule
	keep  time.Duration // the longest window
	seen  map[string][]time.Time
	now   func() time.Time
}

func newLimiter(rules ...rule) *limiter {
	l := &limiter{rules: rules, seen: map[string][]time.Time{}, now: time.Now}
	for _, r := range rules {
		l.keep = max(l.keep, r.window)
	}
	return l
}

// take records an event and returns zero, or returns how long the key must wait.
func (l *limiter) take(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, times := range l.seen {
		if now.Sub(times[len(times)-1]) >= l.keep {
			delete(l.seen, k)
		}
	}
	times := l.seen[key]
	for len(times) > 0 && now.Sub(times[0]) >= l.keep {
		times = times[1:]
	}
	var wait time.Duration
	for _, r := range l.rules {
		// The window is full if the max-th newest event is still inside it.
		if len(times) >= r.max {
			wait = max(wait, r.window-now.Sub(times[len(times)-r.max]))
		}
	}
	if wait > 0 {
		return wait
	}
	l.seen[key] = append(times, now)
	return 0
}

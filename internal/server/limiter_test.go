package server

import (
	"testing"
	"time"
)

func TestSustainedSenderCannotReplaceHistoryQuickly(t *testing.T) {
	l := newLimiter(rule{20, 10 * time.Second}, rule{200, 10 * time.Minute})
	start := time.Unix(0, 0)
	now := start
	l.now = func() time.Time { return now }

	accepted := 0
	for ; now.Sub(start) < time.Hour; now = now.Add(100 * time.Millisecond) {
		if l.take("a") == 0 {
			accepted++
		}
	}
	if accepted != 1200 {
		t.Fatalf("accepted %d in an hour, want 1200", accepted)
	}
	if l.take("b") != 0 {
		t.Fatal("one device must not limit another")
	}
}

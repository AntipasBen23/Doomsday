package chat

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/AntipasBen23/Doomsday/internal/store"
)

func newRoom(t *testing.T) *Room {
	t.Helper()
	l, err := store.Open(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return New(l)
}

func post(t *testing.T, r *Room, id string) uint64 {
	t.Helper()
	seq, err := r.Post(id, "Ada", "hi")
	if err != nil {
		t.Fatal(err)
	}
	return seq
}

func subscribe(t *testing.T, r *Room, logID string, after uint64) *Subscription {
	t.Helper()
	s, err := r.Subscribe(logID, after)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRepeatIsStoredAndSharedOnce(t *testing.T) {
	r := newRoom(t)
	s := subscribe(t, r, "", 0)
	if a, b := post(t, r, "x"), post(t, r, "x"); a != b {
		t.Fatalf("seq %d and %d", a, b)
	}
	if len(s.messages) != 1 {
		t.Fatalf("%d events", len(s.messages))
	}
}

func TestResume(t *testing.T) {
	r := newRoom(t)
	for i := range Recent + 10 {
		post(t, r, fmt.Sprint(i))
	}
	last := uint64(Recent + 10)
	for name, tc := range map[string]struct {
		logID string
		after uint64
		want  int
	}{
		"new phone":      {"", 0, Recent},
		"missed two":     {r.LogID(), last - 2, 2},
		"missed nothing": {r.LogID(), last, 0},
		"missed many":    {r.LogID(), 1, int(last) - 1},
		"different log":  {"other", last - 2, Recent},
		"ahead of log":   {r.LogID(), last + 5, Recent},
	} {
		if got := len(subscribe(t, r, tc.logID, tc.after).Backlog); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}
}

func TestSlowPhoneIsDroppedWithoutBlocking(t *testing.T) {
	r := newRoom(t)
	s := subscribe(t, r, "", 0)
	for i := range queueSize + 1 {
		post(t, r, fmt.Sprint(i))
	}
	n := 0
	for range s.Messages {
		n++
	}
	if n != queueSize {
		t.Fatalf("got %d events before close", n)
	}
	r.Unsubscribe(s)
}

func TestPhoneLimit(t *testing.T) {
	r := newRoom(t)
	for range MaxPhones {
		subscribe(t, r, "", 0)
	}
	if _, err := r.Subscribe("", 0); err != ErrFull {
		t.Fatalf("got %v", err)
	}
}

func TestArrivalsNeverDropAPhone(t *testing.T) {
	r := newRoom(t)
	first := subscribe(t, r, "", 0)
	for range MaxPhones - 1 {
		subscribe(t, r, "", 0)
	}
	if n := <-first.Counts; n != MaxPhones {
		t.Fatalf("count %d", n)
	}
	post(t, r, "x")
	if m, open := <-first.Messages; !open || m.ID != "x" {
		t.Fatal("phone was dropped")
	}
}

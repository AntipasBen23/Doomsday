// Package chat orders messages, removes repeats and fans them out to phones.
package chat

import (
	"errors"
	"sync"
	"time"

	"github.com/AntipasBen23/Doomsday/internal/store"
)

const (
	// Recent is how many messages a new phone is shown.
	Recent = 200
	// MaxPhones is the number of streams served at once.
	MaxPhones = 200
	queueSize = 64
)

// ErrFull reports that no more phones can connect.
var ErrFull = errors.New("too many devices are connected")

// Subscription is one connected phone. Messages is closed if the phone falls
// behind. Counts holds only the latest number of connected phones, so a burst
// of arrivals can never push a phone out.
type Subscription struct {
	Messages <-chan store.Message
	Counts   <-chan int
	Backlog  []store.Message
	Devices  int
	Gap      bool // messages the phone missed are no longer retained

	messages chan store.Message
	counts   chan int
}

// Room is the single writer of the log.
type Room struct {
	mu   sync.Mutex
	log  *store.Log
	subs map[*Subscription]struct{}
	now  func() time.Time
}

// New returns a room backed by log.
func New(log *store.Log) *Room {
	return &Room{log: log, subs: map[*Subscription]struct{}{}, now: time.Now}
}

// LogID identifies the underlying log.
func (r *Room) LogID() string { return r.log.ID() }

// Seen reports the sequence number of an already stored message.
func (r *Room) Seen(id string) (uint64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.log.Seq(id)
}

// Post stores a message and shares it. A repeated ID returns the original number.
func (r *Room) Post(id, name, text string) (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if seq, ok := r.log.Seq(id); ok {
		return seq, nil
	}
	m, err := r.log.Append(store.Message{ID: id, Name: name, Text: text, At: r.now().UnixMilli()})
	if err != nil {
		return 0, err
	}
	r.publish(m)
	return m.Seq, nil
}

// Subscribe registers a phone that last saw message "after" of log logID.
// The backlog and the live stream join with no gap or overlap.
func (r *Room) Subscribe(logID string, after uint64) (*Subscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.subs) >= MaxPhones {
		return nil, ErrFull
	}
	msgs := r.log.Messages()
	s := &Subscription{messages: make(chan store.Message, queueSize), counts: make(chan int, 1)}
	s.Messages, s.Counts = s.messages, s.counts

	start := max(0, len(msgs)-Recent)
	if logID == r.log.ID() && after <= r.log.LastSeq() {
		start = len(msgs)
		for start > 0 && msgs[start-1].Seq > after {
			start--
		}
		s.Gap = start == 0 && len(msgs) > 0 && msgs[0].Seq > after+1
	}
	s.Backlog = append([]store.Message(nil), msgs[start:]...)

	r.count(len(r.subs) + 1)
	r.subs[s] = struct{}{}
	s.Devices = len(r.subs)
	return s, nil
}

// Unsubscribe removes a phone. It is safe to call more than once.
func (r *Room) Unsubscribe(s *Subscription) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.subs[s]; !ok {
		return
	}
	delete(r.subs, s)
	r.count(len(r.subs))
}

// publish must be called with mu held. A phone with a full queue is dropped and
// catches up when it reconnects, so one slow phone never delays the others.
func (r *Room) publish(m store.Message) {
	for s := range r.subs {
		select {
		case s.messages <- m:
		default:
			delete(r.subs, s)
			close(s.messages)
		}
	}
}

// count tells every phone how many are connected, replacing any unread value.
// It must be called with mu held.
func (r *Room) count(n int) {
	for s := range r.subs {
		select {
		case <-s.counts:
		default:
		}
		s.counts <- n
	}
}

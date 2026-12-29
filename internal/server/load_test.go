package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AntipasBen23/Doomsday/internal/chat"
)

// TestEveryStreamGetsEveryMessageAtCapacity fills the room with 199 healthy
// phones and one that never reads.
func TestEveryStreamGetsEveryMessageAtCapacity(t *testing.T) {
	if testing.Short() {
		t.Skip("opens 200 connections")
	}
	ts, room := newServer(t)
	var next atomic.Int32
	handler := ts.Config.Handler
	ts.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := next.Add(1)
		r.RemoteAddr = fmt.Sprintf("10.0.%d.%d:5000", n/250, n%250+1)
		handler.ServeHTTP(w, r)
	})

	stalled, err := net.Dial("tcp", ts.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	fmt.Fprintf(stalled, "GET /events HTTP/1.1\r\nHost: %s\r\n\r\n", ts.Listener.Addr())

	const phones, messages = chat.MaxPhones - 1, 100
	var (
		ready, done sync.WaitGroup
		mu          sync.Mutex
		sentAt      [messages]time.Time
		delays      []time.Duration
	)
	client := ts.Client()
	client.Timeout = time.Minute
	for range phones {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			res, err := client.Get(ts.URL + "/events")
			if err != nil {
				ready.Done()
				t.Error(err)
				return
			}
			defer res.Body.Close()
			lines := bufio.NewReader(res.Body)
			connected := false
			for got := 0; got < messages; {
				line, err := lines.ReadString('\n')
				if err != nil {
					if !connected {
						ready.Done()
					}
					if err != io.EOF {
						t.Error(err)
					}
					t.Errorf("stream ended after %d messages", got)
					return
				}
				if !connected && strings.HasPrefix(line, "event: hello") {
					connected = true
					ready.Done()
				}
				if strings.HasPrefix(line, "data: {\"seq\":") {
					var seq int
					fmt.Sscanf(line, "data: {\"seq\":%d", &seq)
					if seq != got+1 {
						t.Errorf("got seq %d, want %d", seq, got+1)
						return
					}
					mu.Lock()
					delays = append(delays, time.Since(sentAt[got]))
					mu.Unlock()
					got++
				}
			}
		}()
	}
	ready.Wait()

	for i := range messages {
		mu.Lock()
		sentAt[i] = time.Now()
		mu.Unlock()
		if _, err := room.Post(fmt.Sprint(i), "Ada", strings.Repeat("x", maxText)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	done.Wait()

	if len(delays) > 0 {
		slices.Sort(delays)
		t.Logf("95th percentile delivery over loopback: %v", delays[len(delays)*95/100])
	}
}

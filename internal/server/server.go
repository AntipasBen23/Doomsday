// Package server exposes the chat room over plain HTTP and Server-Sent Events.
package server

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/AntipasBen23/Doomsday/internal/chat"
)

//go:embed web/index.html
var page string

const (
	maxBody      = 8 << 10
	maxName      = 30
	maxText      = 1000
	writeTimeout = 10 * time.Second
	heartbeat    = 15 * time.Second
)

type server struct {
	room  *chat.Room
	limit *limiter
	csp   string
}

// New returns the handler for a room.
func New(room *chat.Room) http.Handler {
	s := &server{
		room:  room,
		// The short rule stops bursts. The long one keeps a single device from
		// pushing the retained history out in less than several hours.
		limit: newLimiter(rule{20, 10 * time.Second}, rule{200, 10 * time.Minute}),
		csp: "default-src 'none'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'" +
			"; script-src " + inlineHash(page, "script") +
			"; style-src " + inlineHash(page, "style"),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /events", s.events)
	mux.HandleFunc("POST /messages", s.post)
	return s.guard(mux)
}

// inlineHash is the CSP source for the single inline element with this tag.
func inlineHash(doc, tag string) string {
	_, rest, _ := strings.Cut(doc, "<"+tag+">")
	body, _, _ := strings.Cut(rest, "</"+tag+">")
	sum := sha256.Sum256([]byte(body))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// guard rejects domain names, which stops DNS rebinding, and sets safety headers.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		if _, err := netip.ParseAddr(host); err != nil && host != "localhost" {
			http.Error(w, "open Doomsday using its IP address", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", s.csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *server) index(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, page)
}

func (s *server) post(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		fail(w, http.StatusForbidden, "request came from another website")
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "send JSON")
		return
	}
	// A stalled upload must not hold a connection open forever.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(writeTimeout))

	var in struct{ ID, Name, Text string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "message could not be read")
		return
	}
	in.Name, in.Text = strings.TrimSpace(in.Name), strings.TrimSpace(in.Text)
	switch {
	case !validID(in.ID):
		fail(w, http.StatusBadRequest, "invalid message id")
		return
	case in.Name == "" || utf8.RuneCountInString(in.Name) > maxName || strings.ContainsFunc(in.Name, unicode.IsControl):
		fail(w, http.StatusBadRequest, "name must be 1 to 30 characters")
		return
	case in.Text == "" || utf8.RuneCountInString(in.Text) > maxText:
		fail(w, http.StatusBadRequest, "message must be 1 to 1000 characters")
		return
	}

	// Retries of a stored message cost nothing, so they are not rate limited.
	if _, seen := s.room.Seen(in.ID); !seen {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if wait := s.limit.take(ip); wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
			fail(w, http.StatusTooManyRequests, "sending too fast")
			return
		}
	}

	seq, err := s.room.Post(in.ID, in.Name, in.Text)
	if err != nil {
		log.Printf("could not save a message: %v", err)
		fail(w, http.StatusInsufficientStorage, "the laptop could not save the message")
		return
	}
	reply(w, http.StatusOK, map[string]any{"ok": true, "seq": seq})
}

func validID(id string) bool {
	return len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

func fail(w http.ResponseWriter, status int, reason string) {
	reply(w, status, map[string]any{"ok": false, "error": reason})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	// The header is set by the browser on automatic reconnects and is the newer of the two.
	last := r.Header.Get("Last-Event-ID")
	if last == "" {
		last = r.URL.Query().Get("after")
	}
	logID, n, _ := strings.Cut(last, ":")
	after, err := strconv.ParseUint(n, 10, 64)
	if err != nil {
		logID = ""
	}

	sub, err := s.room.Subscribe(logID, after)
	if errors.Is(err, chat.ErrFull) {
		fail(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	defer s.room.Unsubscribe(sub)
	w.Header().Set("Content-Type", "text/event-stream")

	rc := http.NewResponseController(w)
	id := s.room.LogID()
	send := func(event, eventID string, data any) bool {
		b, err := json.Marshal(data)
		if err != nil || rc.SetWriteDeadline(time.Now().Add(writeTimeout)) != nil {
			return false
		}
		if eventID != "" {
			fmt.Fprintf(w, "id: %s\n", eventID)
		}
		if event != "" {
			fmt.Fprintf(w, "event: %s\n", event)
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	if !send("hello", "", map[string]any{"log": id, "devices": sub.Devices, "gap": sub.Gap}) {
		return
	}
	for _, m := range sub.Backlog {
		if !send("", fmt.Sprintf("%s:%d", id, m.Seq), m) {
			return
		}
	}

	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		ok := true
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			ok = send("ping", "", 0)
		case e, open := <-sub.Events:
			switch {
			case !open:
				return // too slow; the phone reconnects and catches up
			case e.Message != nil:
				ok = send("", fmt.Sprintf("%s:%d", id, e.Message.Seq), e.Message)
			default:
				ok = send("devices", "", e.Devices)
			}
		}
		if !ok {
			return
		}
	}
}

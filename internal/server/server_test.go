package server

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AntipasBen23/Doomsday/internal/chat"
	"github.com/AntipasBen23/Doomsday/internal/store"
)

func newServer(t *testing.T) (*httptest.Server, *chat.Room) {
	t.Helper()
	l, err := store.Open(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	room := chat.New(l)
	ts := httptest.NewServer(New(room))
	t.Cleanup(ts.Close)
	return ts, room
}

func send(t *testing.T, ts *httptest.Server, body string, edit func(*http.Request)) int {
	t.Helper()
	req, _ := http.NewRequest("POST", ts.URL+"/messages", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if edit != nil {
		edit(req)
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func message(id byte, name, text string) string {
	return `{"id":"` + strings.Repeat(string(id), 32) + `","name":"` + name + `","text":"` + text + `"}`
}

func numbered(i int) string {
	return fmt.Sprintf(`{"id":"%032x","name":"Ada","text":"hi"}`, i)
}

func TestRequestChecks(t *testing.T) {
	ts, _ := newServer(t)
	good := message('a', "Ada", "hi")
	for name, tc := range map[string]struct {
		body string
		edit func(*http.Request)
		want int
	}{
		"ok":              {good, nil, 200},
		"domain name":     {good, func(r *http.Request) { r.Host = "evil.example" }, 403},
		"other origin":    {good, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, 403},
		"form post":       {good, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 415},
		"empty name":      {message('b', " ", "hi"), nil, 400},
		"empty text":      {message('b', "Ada", ""), nil, 400},
		"long text":       {message('b', "Ada", strings.Repeat("x", maxText+1)), nil, 400},
		"long multibyte":  {message('c', "Ada", strings.Repeat("é", maxText)), nil, 200},
		"oversized":       {message('b', "Ada", strings.Repeat("x", maxBody)), nil, 400},
		"reordering name": {message('d', `A\u202eda`, "hi"), nil, 200}, // stripped
		"filler name":     {message('b', `\u3164\ufe0f`, "hi"), nil, 400},
		"blank name":      {message('b', `\u200b`, "hi"), nil, 400},
		"cross site":      {good, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
		"bad id":          {`{"id":"1","name":"Ada","text":"hi"}`, nil, 400},
	} {
		if got := send(t, ts, tc.body, tc.edit); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}
}

func TestRateLimitSparesRetries(t *testing.T) {
	ts, _ := newServer(t)
	for i := range 20 {
		if got := send(t, ts, numbered(i), nil); got != 200 {
			t.Fatalf("message %d: %d", i, got)
		}
	}
	if got := send(t, ts, numbered(20), nil); got != 429 {
		t.Fatalf("new message: %d", got)
	}
	if got := send(t, ts, numbered(0), nil); got != 200 {
		t.Fatalf("retry: %d", got)
	}
}

func TestStreamResumesAfterLastEventID(t *testing.T) {
	ts, room := newServer(t)
	for _, text := range []string{"one", "two"} {
		if _, err := room.Post(text, "Ada", text); err != nil {
			t.Fatal(err)
		}
	}
	req, _ := http.NewRequest("GET", ts.URL+"/events", nil)
	req.Header.Set("Last-Event-ID", room.LogID()+":1")
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		if data := lines.Text(); strings.Contains(data, `"text":`) {
			if !strings.Contains(data, `"two"`) {
				t.Fatalf("first message was %s", data)
			}
			return
		}
	}
	t.Fatal("no message received")
}

func TestPagePolicyCoversInlineCode(t *testing.T) {
	if strings.Count(page, "<script") != 1 || strings.Count(page, "<style") != 1 || strings.Contains(page, "\r") {
		t.Fatal("the policy hashes exactly one LF only script and style")
	}
	if strings.Contains(page, "innerHTML") || strings.Contains(page, "://") {
		t.Fatal("page must not use innerHTML or load anything external")
	}
}

func TestHiddenCharactersAreRemovedFromNames(t *testing.T) {
	if got := cleanName("\u200fAda\u202e\n"); got != "Ada" {
		t.Fatalf("got %q", got)
	}
	if got := cleanName("\u0645\u06cc\u200c\u0631"); got != "\u0645\u06cc\u200c\u0631" {
		t.Fatalf("joiner removed: %q", got)
	}
}

func TestForeignPageCannotOpenAStream(t *testing.T) {
	ts, _ := newServer(t)
	req, _ := http.NewRequest("GET", ts.URL+"/events", nil)
	req.Header.Set("Origin", "http://evil.example")
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d", res.StatusCode)
	}
}

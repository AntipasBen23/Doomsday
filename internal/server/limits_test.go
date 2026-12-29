package server

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func openStream(t *testing.T, url string) *bufio.Reader {
	t.Helper()
	res, err := (&http.Client{Timeout: 10 * time.Second}).Get(url + "/events")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	r := bufio.NewReader(res.Body)
	if _, err := r.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNewestStreamsWinForOneAddress(t *testing.T) {
	ts, _ := newServer(t)
	oldest := openStream(t, ts.URL)
	for range maxStreamsPerAddress {
		openStream(t, ts.URL)
	}
	if _, err := io.ReadAll(oldest); err != nil {
		t.Fatalf("oldest stream was not closed cleanly: %v", err)
	}
}

func TestOnlyNearbyAddresses(t *testing.T) {
	for addr, want := range map[string]bool{
		"192.168.1.9:5": true, "10.0.0.2:5": true, "127.0.0.1:5": true,
		"169.254.3.4:5": true, "100.64.0.1:5": true, "[::ffff:172.16.0.1]:5": true,
		"8.8.8.8:5": false, "203.0.113.7:5": false, "junk": false,
	} {
		if local(addr) != want {
			t.Errorf("%s: want %v", addr, want)
		}
	}
}

func TestStreamOutlivesReadTimeoutButStalledBodyDoesNot(t *testing.T) {
	ts, room := newServer(t)
	srv := NewHTTPServer(ts.Config.Handler)
	srv.ReadTimeout, srv.WriteTimeout = 300*time.Millisecond, 300*time.Millisecond
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	defer srv.Close()

	stream := openStream(t, "http://"+l.Addr().String())
	stalled, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	io.WriteString(stalled, "POST /nowhere HTTP/1.1\r\nHost: 127.0.0.1\r\nContent-Length: 100\r\n\r\nx")
	stalled.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(stalled); err != nil {
		t.Fatalf("stalled request was held open: %v", err)
	}

	time.Sleep(500 * time.Millisecond)
	if _, err := room.Post("late", "Ada", "hi"); err != nil {
		t.Fatal(err)
	}
	for {
		line, err := stream.ReadString('\n')
		if err != nil {
			t.Fatalf("stream closed: %v", err)
		}
		if len(line) > 6 && line[:6] == `data: ` && line[6:8] == `{"` && line[8:11] == "seq" {
			return
		}
	}
}

func TestConnectionsPerAddressAreCapped(t *testing.T) {
	inner, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := LimitListener(inner)
	defer l.Close()
	accepted := make(chan net.Conn, maxConnsPerAddress+1)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	dial := func() net.Conn {
		c, err := net.Dial("tcp", inner.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		return c
	}
	var first net.Conn
	for i := range maxConnsPerAddress {
		dial()
		c := <-accepted
		if i == 0 {
			first = c
		}
	}
	if _, err := dial().Read(make([]byte, 1)); err == nil {
		t.Fatal("extra connection stayed open")
	}
	first.Close()
	dial()
	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("closing did not free a slot")
	}
}

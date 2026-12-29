package server

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const (
	maxStreamsPerAddress = 4
	maxConnsPerAddress   = 16
	maxConns             = 512
	readTimeout          = 15 * time.Second
)

// NewHTTPServer returns a server with timeouts that stop a stalled request from
// holding a connection. Event streams are not affected by ReadTimeout.
func NewHTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       readTimeout,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
}

var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

// local reports whether an address can only belong to a nearby network. It
// keeps the chat closed if the laptop also has a public address.
func local(remoteAddr string) bool {
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return false
	}
	a := ap.Addr().Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || sharedRange.Contains(a)
}

// streams limits how many event streams one address holds. A newer stream
// replaces the oldest, so a phone is never locked out by its own dead ones.
type streams struct {
	mu     sync.Mutex
	byAddr map[string][]*context.CancelFunc
}

func (s *streams) add(addr string, cancel context.CancelFunc) (remove func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := &cancel
	list := append(s.byAddr[addr], entry)
	if len(list) > maxStreamsPerAddress {
		(*list[0])()
		list = list[1:]
	}
	s.byAddr[addr] = list
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		list := s.byAddr[addr]
		for i, e := range list {
			if e == entry {
				list = append(list[:i:i], list[i+1:]...)
				break
			}
		}
		if len(list) == 0 {
			delete(s.byAddr, addr)
		} else {
			s.byAddr[addr] = list
		}
	}
}

// LimitListener closes connections beyond the total or per address limit.
func LimitListener(l net.Listener) net.Listener {
	return &limitListener{Listener: l, perAddr: map[string]int{}}
}

type limitListener struct {
	net.Listener
	mu      sync.Mutex
	total   int
	perAddr map[string]int
}

func (l *limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		addr, _, _ := net.SplitHostPort(c.RemoteAddr().String())
		if l.take(addr) {
			return &limitedConn{Conn: c, release: sync.OnceFunc(func() { l.release(addr) })}, nil
		}
		c.Close()
	}
}

func (l *limitListener) take(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total >= maxConns || l.perAddr[addr] >= maxConnsPerAddress {
		return false
	}
	l.total++
	l.perAddr[addr]++
	return true
}

func (l *limitListener) release(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total--
	if l.perAddr[addr]--; l.perAddr[addr] == 0 {
		delete(l.perAddr, addr)
	}
}

type limitedConn struct {
	net.Conn
	release func()
}

func (c *limitedConn) Close() error {
	defer c.release()
	return c.Conn.Close()
}

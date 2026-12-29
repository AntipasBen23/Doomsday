package server

import (
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const (
	maxStreamsPerAddress = 8 // several phones can share one address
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
		// Event streams move this deadline forward before every write.
		WriteTimeout:   readTimeout,
		IdleTimeout:    time.Minute,
		MaxHeaderBytes: 16 << 10,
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

// streams tracks the event streams of each address, so that a newer one can
// replace the oldest and a phone is not locked out by its own dead ones.
type streams struct {
	mu     sync.Mutex
	byAddr map[string][]*func()
}

// add registers a stream by the function that ends it.
func (s *streams) add(addr string, end func()) (remove func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := &end
	s.byAddr[addr] = append(s.byAddr[addr], entry)
	for len(s.byAddr[addr]) > maxStreamsPerAddress {
		s.endOldestLocked(addr)
	}
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		list := s.byAddr[addr]
		for i, e := range list {
			if e == entry {
				s.set(addr, append(list[:i:i], list[i+1:]...))
				return
			}
		}
	}
}

// endOldest ends the address's oldest stream and reports whether it had one.
func (s *streams) endOldest(addr string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endOldestLocked(addr)
}

func (s *streams) endOldestLocked(addr string) bool {
	list := s.byAddr[addr]
	if len(list) == 0 {
		return false
	}
	(*list[0])()
	s.set(addr, list[1:])
	return true
}

func (s *streams) set(addr string, list []*func()) {
	if len(list) == 0 {
		delete(s.byAddr, addr)
		return
	}
	s.byAddr[addr] = list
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
		remote := c.RemoteAddr().String()
		addr, _, _ := net.SplitHostPort(remote)
		// Refuse outsiders here so they cannot use up the connection budget.
		if local(remote) && l.take(addr) {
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

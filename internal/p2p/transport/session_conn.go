package transport

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"disktronet/internal/p2p/relay"
)

// sessionConn adapts a message-oriented relay.Session to net.Conn for simple usage.
// Note: This is a best-effort adapter; it sends each Write as a single message and
// reads messages sequentially to satisfy Read calls. Deadlines are stored but not
// strictly enforced by the underlying Session.
type sessionConn struct {
	s   relay.Session
	buf []byte
	mu  sync.Mutex

	rdl time.Time
	wdl time.Time
}

func NewSessionConn(s relay.Session) net.Conn { return &sessionConn{s: s} }

func (c *sessionConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.buf) == 0 {
		b, err := c.s.Recv()
		if err != nil { return 0, err }
		c.buf = b
	}
	n := copy(p, c.buf)
	c.buf = c.buf[n:]
	return n, nil
}

func (c *sessionConn) Write(p []byte) (int, error) {
	// send as a single message; if too large, return short write
	if err := c.s.Send(p); err != nil {
		if errors.Is(err, io.ErrShortWrite) {
			return 0, io.ErrShortWrite
		}
		return 0, err
	}
	return len(p), nil
}

func (c *sessionConn) Close() error { return c.s.Close() }

func (c *sessionConn) LocalAddr() net.Addr  { return dummyAddr("session://local") }
func (c *sessionConn) RemoteAddr() net.Addr { return dummyAddr("session://remote") }

func (c *sessionConn) SetDeadline(t time.Time) error      { c.rdl, c.wdl = t, t; return nil }
func (c *sessionConn) SetReadDeadline(t time.Time) error  { c.rdl = t; return nil }
func (c *sessionConn) SetWriteDeadline(t time.Time) error { c.wdl = t; return nil }

type dummyAddr string

func (d dummyAddr) Network() string { return "session" }
func (d dummyAddr) String() string  { return string(d) }

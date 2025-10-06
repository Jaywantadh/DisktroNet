package transport

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestConnManagerEnsureAndClose(t *testing.T) {
	var dials uint32
	srvCh := make(chan net.Conn, 1)
	opts := ConnMgrOptions{
		MaxConnsPerPeer: 1,
		IdleTimeout:     500 * time.Millisecond,
		HeartbeatEvery:  200 * time.Millisecond,
		DialTimeout:     time.Second,
		BackoffMin:      50 * time.Millisecond,
		BackoffMax:      500 * time.Millisecond,
		DialFunc: func(ctx context.Context, addr string) (net.Conn, error) {
			atomic.AddUint32(&dials, 1)
			c1, c2 := net.Pipe()
			srvCh <- c2
			return c1, nil
		},
	}
	cm := NewConnManager(opts)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := cm.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	// First ensure should dial
	c, err := cm.Ensure(ctx, "peerA", "ignored")
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if c == nil {
		t.Fatal("nil conn")
	}
	if atomic.LoadUint32(&dials) != 1 {
		t.Fatalf("expected 1 dial, got %d", dials)
	}

	// Second ensure should reuse
	c2, err := cm.Ensure(ctx, "peerA", "ignored")
	if err != nil {
		t.Fatalf("ensure2: %v", err)
	}
	if c2 != c {
		t.Fatal("expected same connection instance")
	}
	if atomic.LoadUint32(&dials) != 1 {
		t.Fatalf("expected still 1 dial, got %d", dials)
	}

	// Close peer
	if err := cm.ClosePeer("peerA"); err != nil {
		t.Fatalf("close peer: %v", err)
	}
	// give some time for close
	time.Sleep(50 * time.Millisecond)
	if _, err := c.Read(make([]byte, 1)); err == nil {
		// read on a closed pipe should error
		t.Fatal("expected read error after close")
	}
}

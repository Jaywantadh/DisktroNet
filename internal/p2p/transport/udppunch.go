package transport

import (
	"context"
	"errors"
	"net"
	"time"
)

// UDPHolePuncher attempts simple UDP hole punching by repeatedly
// sending empty datagrams to the remote while listening for any
// incoming packets on the local socket. It succeeds once a packet
// from the remote is received (or any packet if NAT rewrites addr).
//
// NOTE: Real NAT traversal requires coordination to exchange public
// endpoints (e.g., via Rendezvous) and may still fail on symmetric NATs.
// This puncher is a pragmatic implementation suitable for many NATs.
//
// localAddr and remoteAddr are UDP host:port pairs.
// If localAddr is empty, it binds to ":0" (ephemeral port).
//
// Success criterion: a read arrives before context deadline.
// Failure: context canceled/deadline or bind/dial errors.

type UDPHolePuncher struct {
	Attempts int
	Interval time.Duration
	ReadTimeout time.Duration
}

func (p UDPHolePuncher) Punch(ctx context.Context, localAddr, remoteAddr string) error {
	if remoteAddr == "" {
		return errors.New("remote addr required")
	}
	if p.Attempts <= 0 { p.Attempts = 20 }
	if p.Interval <= 0 { p.Interval = 100 * time.Millisecond }
	if p.ReadTimeout <= 0 { p.ReadTimeout = 500 * time.Millisecond }

	laddr := localAddr
	if laddr == "" { laddr = ":0" }
	pc, err := net.ListenPacket("udp", laddr)
	if err != nil { return err }
	defer pc.Close()

	raddr, err := net.ResolveUDPAddr("udp", remoteAddr)
	if err != nil { return err }

	// sender goroutine
	sendDone := make(chan struct{})
	go func() {
		buf := []byte{0x0}
		for i := 0; i < p.Attempts; i++ {
			// best effort send
			_, _ = pc.WriteTo(buf, raddr)
			select {
			case <-ctx.Done():
				close(sendDone)
				return
			case <-time.After(p.Interval):
			}
		}
		close(sendDone)
	}()

	buf := make([]byte, 1)
	for {
		// apply short read deadline to allow ctx checks
		_ = pc.SetReadDeadline(time.Now().Add(p.ReadTimeout))
		_, _, err := pc.ReadFrom(buf)
		if err == nil {
			return nil // received any packet
		}
		netErr, ok := err.(net.Error)
		if !ok || !netErr.Timeout() {
			// non-timeout read error: keep trying unless ctx done
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sendDone:
			// no reads and no more sends; extend once more to catch late packets
			_ = pc.SetReadDeadline(time.Now().Add(p.ReadTimeout))
			_, _, err2 := pc.ReadFrom(buf)
			if err2 == nil { return nil }
			return errors.New("udp punch timed out")
		default:
		}
	}
}

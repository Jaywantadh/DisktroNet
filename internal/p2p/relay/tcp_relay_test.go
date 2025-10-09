package relay

import (
	"context"
	"testing"
	"time"
)

func TestTCPRelay_PairAndExchange(t *testing.T) {
	s := &TCPRelayServer{Addr: ":0", IdleTimeout: 5 * time.Second}
	if err := s.Start(); err != nil { t.Fatalf("start: %v", err) }
	defer s.Close()

	c := TCPRelayClient{Addr: s.AddrString(), IdleTimeout: 2 * time.Second}

	ctx := context.Background()
	// Open A and B to same dest key
	aCh := make(chan Session, 1)
	go func(){ as, err := c.Open(ctx, "peerX"); if err == nil { aCh <- as } }()
	bs, err := c.Open(ctx, "peerX")
	if err != nil { t.Fatalf("open B: %v", err) }
	as := <-aCh

	defer as.Close(); defer bs.Close()

	if err := as.Send([]byte("ping")); err != nil { t.Fatalf("send: %v", err) }
	msg, err := bs.Recv(); if err != nil { t.Fatalf("recv: %v", err) }
	if string(msg) != "ping" { t.Fatalf("unexpected: %q", msg) }
}

func TestTCPRelay_ClosePropagation(t *testing.T) {
	s := &TCPRelayServer{Addr: ":0", IdleTimeout: 5 * time.Second}
	if err := s.Start(); err != nil { t.Fatalf("start: %v", err) }
	defer s.Close()
	c := TCPRelayClient{Addr: s.AddrString(), IdleTimeout: 2 * time.Second, KeepaliveEvery: 200 * time.Millisecond}

	ctx := context.Background()
	aCh := make(chan Session, 1)
	go func(){ as, err := c.Open(ctx, "peerY"); if err == nil { aCh <- as } }()
	bs, err := c.Open(ctx, "peerY")
	if err != nil { t.Fatalf("open B: %v", err) }
	as := <-aCh

	// Close A, expect B Recv to EOF within timeout when reading a message
	_ = as.Close()
	bs.(*tcpSession).idle = 500 * time.Millisecond
	_, err = bs.Recv()
	if err == nil { t.Fatalf("expected error after close") }
}

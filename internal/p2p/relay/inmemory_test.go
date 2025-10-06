package relay

import (
	"context"
	"testing"
	"time"
)

func TestInMemoryRelay_PairAndEcho(t *testing.T) {
	r := InMemoryRelay{}
	ctx := context.Background()

	// Peer A open
	aCh := make(chan Session, 1)
	go func(){ s, err := r.Open(ctx, "peerB"); if err == nil { aCh <- s } }()

	// Peer B open
	b, err := r.Open(ctx, "peerB")
	if err != nil { t.Fatalf("b open: %v", err) }
	var a Session
	select {
	case a = <-aCh:
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for peer A session")
	}

	defer a.Close(); defer b.Close()

	// A -> B
	if err := a.Send([]byte("hello")); err != nil { t.Fatalf("send: %v", err) }
	msg, err := b.Recv(); if err != nil { t.Fatalf("recv: %v", err) }
	if string(msg) != "hello" { t.Fatalf("unexpected: %q", msg) }
}

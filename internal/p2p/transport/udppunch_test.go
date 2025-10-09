package transport

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

func freeUDPAddr() (string, error) {
    pc, err := net.ListenPacket("udp", "127.0.0.1:0")
    if err != nil { return "", err }
    addr := pc.LocalAddr().(*net.UDPAddr)
    _ = pc.Close()
    return net.JoinHostPort("127.0.0.1",  itoa(addr.Port)), nil
}

func itoa(p int) string { return fmt.Sprintf("%d", p) }

func TestUDPHolePuncher_LoopbackPair(t *testing.T) {
    // acquire two local addresses
    la, err := freeUDPAddr(); if err != nil { t.Fatal(err) }
    lb, err := freeUDPAddr(); if err != nil { t.Fatal(err) }

	p := UDPHolePuncher{Attempts: 200, Interval: 10 * time.Millisecond, ReadTimeout: 30 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 5 * time.Second)
	defer cancel()

	doneA := make(chan error, 1)
	go func(){ doneA <- p.Punch(ctx, la, lb) }()
	errB := p.Punch(ctx, lb, la)
	if errA := <-doneA; errA != nil {
		t.Fatalf("punch A: %v", errA)
	}
	if errB != nil {
		t.Fatalf("punch B: %v", errB)
	}
}

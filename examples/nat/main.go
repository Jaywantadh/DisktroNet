package main

import (
	"context"
	"fmt"
	"net"
	"time"

	"disktronet/internal/p2p/transport"
)

func freeUDPAddr() (string, error) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil { return "", err }
	addr := pc.LocalAddr().(*net.UDPAddr)
	_ = pc.Close()
	return fmt.Sprintf("127.0.0.1:%d", addr.Port), nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Rendezvous for exchanging endpoints (in-process demo)
	rz := transport.NewInMemoryRendezvous()
	punch := transport.UDPHolePuncher{Attempts: 50, Interval: 30 * time.Millisecond, ReadTimeout: 50 * time.Millisecond}

	// Allocate two local UDP addresses (simulating two peers behind NAT)
	la, err := freeUDPAddr(); if err != nil { panic(err) }
	lb, err := freeUDPAddr(); if err != nil { panic(err) }

	// Orchestrators for A and B (disable direct TCP by leaving TCPDial nil)
	oA := transport.NATOrchestrator{Rendezvous: rz, HolePunch: punch, UDPLocalAddr: la, PunchTimeout: 3 * time.Second}
	oB := transport.NATOrchestrator{Rendezvous: rz, HolePunch: punch, UDPLocalAddr: lb, PunchTimeout: 3 * time.Second}

	resCh := make(chan string, 2)
	go func(){
		res, err := oA.Connect(ctx, "peerA", "peerB", "")
		if err != nil { resCh <- fmt.Sprintf("A failed: %v", err); return }
		resCh <- fmt.Sprintf("A mode: %s", res.Mode)
	}()
	go func(){
		res, err := oB.Connect(ctx, "peerB", "peerA", "")
		if err != nil { resCh <- fmt.Sprintf("B failed: %v", err); return }
		resCh <- fmt.Sprintf("B mode: %s", res.Mode)
	}()

	for i := 0; i < 2; i++ {
		fmt.Println(<-resCh)
	}
}

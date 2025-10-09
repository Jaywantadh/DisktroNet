package main

import (
	"context"
	"fmt"
	"time"

	"disktronet/internal/p2p/relay"
	"disktronet/internal/p2p/transport"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start a TCP relay server on an ephemeral port
	s := &relay.TCPRelayServer{Addr: ":0", IdleTimeout: 30 * time.Second}
	if err := s.Start(); err != nil { panic(err) }
	defer s.Close()
	fmt.Println("Relay server listening:", s.AddrString())

	// Configure NAT orchestrators to force relay fallback:
	// - Leave TCPDial nil (so direct TCP fails)
	// - Leave Rendezvous/HolePunch nil (so punching is skipped)
	client := relay.TCPRelayClient{Addr: s.AddrString(), IdleTimeout: 30 * time.Second}
	oA := transport.NATOrchestrator{RelayClient: client}
	oB := transport.NATOrchestrator{RelayClient: client}

	resCh := make(chan string, 2)
	go func(){
		res, err := oA.Connect(ctx, "peerA", "peerB", "")
		if err != nil { resCh <- fmt.Sprintf("A failed: %v", err); return }
		resCh <- fmt.Sprintf("A mode: %s", res.Mode)
		if res.Relay != nil {
			_ = res.Relay.Send([]byte("hello from A"))
		}
	}()
	go func(){
		res, err := oB.Connect(ctx, "peerB", "peerA", "")
		if err != nil { resCh <- fmt.Sprintf("B failed: %v", err); return }
		resCh <- fmt.Sprintf("B mode: %s", res.Mode)
		if res.Relay != nil {
			msg, _ := res.Relay.Recv()
			fmt.Println("B received:", string(msg))
		}
	}()

	for i := 0; i < 2; i++ {
		fmt.Println(<-resCh)
	}
}

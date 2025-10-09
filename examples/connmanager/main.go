package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"time"

	"disktronet/internal/p2p/transport"
)

// simple TCP echo server for demo
func startEcho(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil { return nil, err }
	go func(){
		for {
			c, err := ln.Accept()
			if err != nil { return }
			go func(conn net.Conn){
				defer conn.Close()
				r := bufio.NewReader(conn)
				for {
					b := make([]byte, 5)
					if _, err := r.Read(b); err != nil { return }
					if _, err := conn.Write(b); err != nil { return }
				}
			}(c)
		}
	}()
	return ln, nil
}

func main() {
	// Start local echo server to simulate direct connectivity
	ln, err := startEcho("127.0.0.1:0")
	if err != nil { panic(err) }
	defer ln.Close()

	// Build orchestrator used by ConnManager escalation policy
	o := &transport.NATOrchestrator{
		TCPDial: func(ctx context.Context, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		},
		DialTimeout: 5 * time.Second,
	}

	cm := transport.NewConnManager(transport.ConnMgrOptions{
		MaxConnsPerPeer: 2,
		IdleTimeout:     30 * time.Second,
		HeartbeatEvery:  15 * time.Second,
		DialTimeout:     5 * time.Second,
		BackoffMin:      200 * time.Millisecond,
		BackoffMax:      3 * time.Second,
		Orchestrator:    o,
		SelfID:          "peerA",
	})
	if err := cm.Start(context.Background()); err != nil { panic(err) }
	defer cm.Stop(context.Background())

	peerID := "peerB"
	addr := ln.Addr().String()
	fmt.Println("Ensuring connection to", peerID, "at", addr)
	c, err := cm.Ensure(context.Background(), peerID, addr)
	if err != nil { panic(err) }
	defer c.Close()

	if _, err := c.Write([]byte("hello")); err != nil { panic(err) }
	buf := make([]byte, 5)
	if _, err := c.Read(buf); err != nil { panic(err) }
	fmt.Println("echo:", string(buf))
}

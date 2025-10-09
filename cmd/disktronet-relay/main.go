package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"os"
	"os/signal"
	"syscall"

	"disktronet/internal/p2p/relay"
)

func main() {
	addr := flag.String("addr", ":9000", "listen address, e.g. :9000")
	idle := flag.Duration("idle", 60*time.Second, "idle timeout for sessions")
	maxf := flag.Uint("maxframe", 8<<20, "maximum frame payload size in bytes")
	flag.Parse()

	s := &relay.TCPRelayServer{Addr: *addr, IdleTimeout: *idle, MaxFrame: uint32(*maxf)}
	if err := s.Start(); err != nil {
		log.Fatalf("failed to start relay: %v", err)
	}
	defer s.Close()
	fmt.Printf("disktronet-relay listening on %s\n", s.AddrString())

	// wait for interrupt
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	fmt.Println("shutting down relay...")
}

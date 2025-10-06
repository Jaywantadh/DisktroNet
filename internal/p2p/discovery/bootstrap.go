package discovery

import (
	"context"
	"net"
	"time"
)

// BootstrapSource provides lists of peers, either static or via DNS seeds.
type BootstrapSource interface {
	Peers(ctx context.Context) ([]net.TCPAddr, error)
}

// StaticBootstrap is a simple static list of peers.
type StaticBootstrap struct {
	peers []net.TCPAddr
}

func NewStaticBootstrap(peers []net.TCPAddr) *StaticBootstrap {
	return &StaticBootstrap{peers: peers}
}

func (s *StaticBootstrap) Peers(ctx context.Context) ([]net.TCPAddr, error) {
	return s.peers, nil
}

// DNSBootstrap resolves peers via DNS SRV or A records.
type DNSBootstrap struct {
	name string
	port int
}

func NewDNSBootstrap(name string, port int) *DNSBootstrap {
	return &DNSBootstrap{name: name, port: port}
}

func (d *DNSBootstrap) Peers(ctx context.Context) ([]net.TCPAddr, error) {
	// Simple A-record lookup as a placeholder.
	hosts, err := net.DefaultResolver.LookupHost(ctx, d.name)
	if err != nil {
		return nil, err
	}
	out := make([]net.TCPAddr, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, net.TCPAddr{IP: net.ParseIP(h), Port: d.port})
	}
	// Backoff or rate limit logic can be added here; respecting context.
	_ = time.Now()
	return out, nil
}

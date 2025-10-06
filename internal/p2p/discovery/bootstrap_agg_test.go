package discovery_test

import (
	"context"
	"net"
	"testing"
	"time"

	"disktronet/internal/p2p/discovery"
)

type fakeSource struct{ addrs []net.TCPAddr }

func (f fakeSource) Peers(ctx context.Context) ([]net.TCPAddr, error) {
	_ = ctx
	return f.addrs, nil
}

func TestAggregatorDedupAndOrder(t *testing.T) {
	s1 := fakeSource{addrs: []net.TCPAddr{{IP: net.ParseIP("127.0.0.1"), Port: 9000}, {IP: net.ParseIP("10.0.0.2"), Port: 8000}}}
	s2 := fakeSource{addrs: []net.TCPAddr{{IP: net.ParseIP("127.0.0.1"), Port: 9000}, {IP: net.ParseIP("10.0.0.3"), Port: 8001}}}
	agg := discovery.Aggregator{Sources: []discovery.BootstrapSource{s1, s2}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	peers, err := agg.Peers(ctx)
	if err != nil {
		t.Fatalf("agg peers: %v", err)
	}
	if len(peers) != 3 {
		t.Fatalf("expected 3 unique peers, got %d: %+v", len(peers), peers)
	}
	// Check stable ordering
	if !(peers[0].String() <= peers[1].String() && peers[1].String() <= peers[2].String()) {
		t.Fatalf("peers not sorted: %+v", peers)
	}
}

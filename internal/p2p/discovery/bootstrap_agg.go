package discovery

import (
	"context"
	"net"
	"sort"
)

// Aggregator merges peers from multiple BootstrapSource implementations with de-dup.
type Aggregator struct {
	Sources []BootstrapSource
}

func (a Aggregator) Peers(ctx context.Context) ([]net.TCPAddr, error) {
	seen := make(map[string]struct{})
	var merged []net.TCPAddr
	for _, s := range a.Sources {
		peers, err := s.Peers(ctx)
		if err != nil {
			// skip failing source; could also collect errors
			continue
		}
		for _, p := range peers {
			key := p.String()
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, p)
		}
	}
	// Stable order for determinism in tests
	sort.Slice(merged, func(i, j int) bool { return merged[i].String() < merged[j].String() })
	return merged, nil
}

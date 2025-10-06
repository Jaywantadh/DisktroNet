package discovery_test

import (
	"context"
	"testing"
	"time"

	"disktronet/internal/p2p/discovery"
)

func TestZeroconfAdvertiserLifecycle(t *testing.T) {
	adv := discovery.NewZeroconfAdvertiser("testnode", 9999)
	ctx := context.Background()
	if err := adv.Start(ctx); err != nil {
		t.Skipf("mdns not available in test env: %v", err)
	}
	defer adv.Stop()

	br := discovery.ZeroconfBrowser{}
	_, _ = br.Browse(ctx, 500*time.Millisecond)
}

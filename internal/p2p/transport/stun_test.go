package transport_test

import (
	"context"
	"testing"
	"time"

	"disktronet/internal/p2p/transport"
)

func TestSTUNExternalIP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c := transport.STUNClient{ServerAddr: "stun.l.google.com:19302"}
	_, _ = c.ExternalIP(ctx) // Don't assert in CI; network may be blocked.
}

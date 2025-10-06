package peer_test

import (
	"testing"

	"disktronet/internal/p2p/peer"
)

func TestGenerate(t *testing.T) {
	id, err := peer.Generate("localhost", 9000, "client")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if id.PeerID == "" || len(id.PubKey) == 0 || id.PrivKey == nil {
		t.Fatal("invalid identity")
	}
}

package peer

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"

	"github.com/multiformats/go-multibase"
)

// ID represents a base58-like printable peer ID. We use base64-url for now to avoid extra deps at core.
// If you prefer base58, swap to a base58 encoder in a thin wrapper later.
type ID string

// Meta captures local peer metadata.
type Meta struct {
	Host      string
	Port      int
	NodeType  string // e.g., "client", "relay", "bootstrap"
	PublicKey []byte
}

// Identity holds the keypair and identity of a node.
type Identity struct {
	PeerID  ID
	PrivKey ed25519.PrivateKey
	PubKey  ed25519.PublicKey
	Meta    Meta
}

// Generate creates a new Ed25519 identity and encodes the PeerID.
func Generate(host string, port int, nodeType string) (*Identity, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ed25519: %w", err)
	}
	pid := encodePeerID(pub)
	return &Identity{
		PeerID:  pid,
		PrivKey: priv,
		PubKey:  pub,
		Meta: Meta{Host: host, Port: port, NodeType: nodeType, PublicKey: pub},
	}, nil
}

// encodePeerID encodes the public key into a printable peer ID.
func encodePeerID(pub ed25519.PublicKey) ID {
	str, err := multibase.Encode(multibase.Base58BTC, pub)
	if err != nil {
		// In practice, this should never fail for raw bytes; fallback to hex-like string if needed.
		return ID(fmt.Sprintf("z%s", string(pub)))
	}
	return ID(str)
}

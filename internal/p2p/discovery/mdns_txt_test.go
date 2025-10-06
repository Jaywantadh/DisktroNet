package discovery_test

import (
	"testing"

	"disktronet/internal/p2p/discovery"
)

func TestEncodeParseTXT(t *testing.T) {
	txt := discovery.EncodeTXT("zPeer", "relay", 9999)
	m := discovery.ParseTXT(txt)
	if m["peerid"] != "zPeer" {
		t.Fatalf("peerid mismatch: %v", m)
	}
	if m["nodetype"] != "relay" {
		t.Fatalf("nodetype mismatch: %v", m)
	}
	if m["port"] != "9999" {
		t.Fatalf("port mismatch: %v", m)
	}
}

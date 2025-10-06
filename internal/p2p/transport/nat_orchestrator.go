package transport

import (
	"context"
	"errors"
	"net"
	"time"

	"disktronet/internal/p2p/relay"
)

// Rendezvous coordinates UDP hole punching by exchanging endpoints.
// Implementation is app-specific (could be a simple HTTP service or a peer acting as coordinator).
type Rendezvous interface {
	Exchange(ctx context.Context, selfID, peerID string, selfAddr string) (peerPublicAddr string, err error)
}

// ConnectMode indicates which path succeeded.
type ConnectMode string

const (
	ConnectDirectTCP ConnectMode = "direct_tcp"
	ConnectUDPHole  ConnectMode = "udp_hole_punch"
	ConnectRelay    ConnectMode = "relay"
)

// ConnectResult encapsulates the outcome of orchestrated NAT traversal.
type ConnectResult struct {
	Mode  ConnectMode
	Conn  net.Conn        // set for direct TCP and optionally for UDP-based streams (if wrapped)
	Relay relay.Session   // set if relay fallback is used
}

// NATOrchestrator ties together STUN, direct TCP dial, UDP hole punching, and relay fallback.
type NATOrchestrator struct {
	TCPDial     func(ctx context.Context, addr string) (net.Conn, error)
	STUN        STUNClient
	HolePunch   HolePuncher
	Rendezvous  Rendezvous
	RelayClient relay.CircuitRelay

	DialTimeout  time.Duration
	PunchTimeout time.Duration
}

// Connect attempts, in order:
// 1) Direct TCP
// 2) UDP hole punching using Rendezvous to exchange addresses
// 3) Relay fallback via Circuit Relay
func (o NATOrchestrator) Connect(ctx context.Context, selfID, peerID, peerTCPAddr string) (ConnectResult, error) {
	// Step 1: try direct TCP
	if o.TCPDial != nil {
		dctx := ctx
		if o.DialTimeout > 0 {
			var cancel context.CancelFunc
			dctx, cancel = context.WithTimeout(ctx, o.DialTimeout)
			defer cancel()
		}
		if c, err := o.TCPDial(dctx, peerTCPAddr); err == nil {
			return ConnectResult{Mode: ConnectDirectTCP, Conn: c}, nil
		}
	}

	// Step 2: UDP hole punching (best-effort)
	if o.Rendezvous != nil && o.HolePunch != nil {
		pctx := ctx
		if o.PunchTimeout > 0 {
			var cancel context.CancelFunc
			pctx, cancel = context.WithTimeout(ctx, o.PunchTimeout)
			defer cancel()
		}
		// Obtain our external addr via STUN (optional but helpful)
		_ , _ = o.STUN.ExternalIP(pctx)
		peerPub, err := o.Rendezvous.Exchange(pctx, selfID, peerID, "")
		if err == nil && peerPub != "" {
			if err := o.HolePunch.Punch(pctx, "", peerPub); err == nil {
				// At this stage, an application can switch to UDP-based comms using the punched path.
				// Returning nil Conn but reporting UDP hole punching mode is acceptable for higher layers to act upon.
				return ConnectResult{Mode: ConnectUDPHole}, nil
			}
		}
	}

	// Step 3: relay fallback
	if o.RelayClient != nil {
		sess, err := o.RelayClient.Open(ctx, peerID)
		if err == nil {
			return ConnectResult{Mode: ConnectRelay, Relay: sess}, nil
		}
	}
	return ConnectResult{}, errors.New("no viable path to peer")
}

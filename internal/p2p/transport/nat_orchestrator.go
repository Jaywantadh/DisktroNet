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
    Conn  net.Conn        // set for direct TCP
    Relay relay.Session   // set if relay fallback is used
}

// NATOrchestrator ties together STUN, direct TCP dial, UDP hole punching, and relay fallback.
type NATOrchestrator struct {
    TCPDial     func(ctx context.Context, addr string) (net.Conn, error)
    STUN        STUNClient
    HolePunch   HolePuncher
    Rendezvous  Rendezvous
    RelayClient relay.CircuitRelay
    Handshake   Handshake
    // Optional NAT detector for symmetric NAT heuristic
    Detector   *NATDetector

    DialTimeout  time.Duration
    PunchTimeout time.Duration

    // Optional: if set, used as the UDP local address (host:port) to bind
    // for hole punching and published via Rendezvous. Useful for demos or
    // environments where you pre-allocate ports.
    UDPLocalAddr string
}

// Connect attempts, in order:
// 1) Direct TCP (optionally wrapped with Handshake)
// 2) UDP hole punching via Rendezvous (skipped if Detector says symmetric NAT)
// 3) Relay fallback via Circuit Relay
func (o NATOrchestrator) Connect(ctx context.Context, selfID, peerID, peerTCPAddr string) (ConnectResult, error) {
    // Step 1: try direct TCP
    if o.TCPDial != nil {
        Metrics.DialAttempt(peerID)
        dctx := ctx
        if o.DialTimeout > 0 {
            var cancel context.CancelFunc
            dctx, cancel = context.WithTimeout(ctx, o.DialTimeout)
            defer cancel()
        }
        if c, err := o.TCPDial(dctx, peerTCPAddr); err == nil {
            if o.Handshake != nil {
                if sc, err2 := o.Handshake.Client(c); err2 == nil {
                    Metrics.DialSuccess(string(ConnectDirectTCP))
                    return ConnectResult{Mode: ConnectDirectTCP, Conn: sc}, nil
                }
                _ = c.Close() // handshake failed; continue to other paths
            } else {
                Metrics.DialSuccess(string(ConnectDirectTCP))
                return ConnectResult{Mode: ConnectDirectTCP, Conn: c}, nil
            }
        } else {
            Metrics.DialFailure(string(ConnectDirectTCP))
        }
    }

    // Step 2: UDP hole punching (best-effort), unless detector says symmetric NAT
    if o.Rendezvous != nil && o.HolePunch != nil {
        if o.Detector != nil {
            // run a quick detection with a bounded timeout derived from PunchTimeout
            dctx := ctx
            if o.PunchTimeout > 0 {
                var cancel context.CancelFunc
                // allow up to half of PunchTimeout for detection
                dctx, cancel = context.WithTimeout(ctx, o.PunchTimeout/2)
                defer cancel()
            }
            if natType, _, _ := o.Detector.Detect(dctx); natType == NATSymmetric {
                // Skip punching path; symmetric NATs generally cannot be hole punched reliably
                goto RELAYFALLBACK
            }
        }
        pctx := ctx
        if o.PunchTimeout > 0 {
            var cancel context.CancelFunc
            pctx, cancel = context.WithTimeout(ctx, o.PunchTimeout)
            defer cancel()
        }
        // Optionally obtain external IP via STUN (not used directly here)
        Metrics.STUNQuery()
        _, _ = o.STUN.ExternalIP(pctx)
        Metrics.STUNResult()
        // Publish our UDP local address if provided
        selfUDP := o.UDPLocalAddr
        peerPub, err := o.Rendezvous.Exchange(pctx, selfID, peerID, selfUDP)
        if err == nil && peerPub != "" {
            laddr := o.UDPLocalAddr // bind specific port if provided
            Metrics.PunchAttempt()
            if err := o.HolePunch.Punch(pctx, laddr, peerPub); err == nil {
                Metrics.PunchSuccess()
                return ConnectResult{Mode: ConnectUDPHole}, nil
            }
            Metrics.PunchFailure()
        }
    }

RELAYFALLBACK:
    // Step 3: relay fallback
    if o.RelayClient != nil {
        sess, err := o.RelayClient.Open(ctx, peerID)
        if err == nil {
            Metrics.RelayOpenSuccess()
            return ConnectResult{Mode: ConnectRelay, Relay: sess}, nil
        }
        Metrics.RelayOpenFailure()
    }
    return ConnectResult{}, errors.New("no viable path to peer")
}

# DisktroNet

[![DisktroNet](./DisktroNet.png)](https://disktronet-documentation.vercel.app/)
## Tap the Icon for Documentation Website.

Documentation: [Architecture](./ARCHITECTURE.md) | [API Reference](./API_REFERENCE.md) | [Specification](./SPECIFICATION.md)

## Overview
- DisktroNet is a modular P2P stack with progressive phases:
  1) Identity & Discovery
  2) Transport & Connection Management
  3) NAT Traversal
  4) Relay

## Directory Layout
```
internal/p2p/
  config/      # Identity + keystore (PEM or RAW seed), Base58BTC PeerID
  discovery/   # mDNS, bootstrap (static/DNS), TXT helpers
  transport/   # ConnManager, NATOrchestrator, handshake adapters
  relay/       # Circuit relay interfaces and in-memory implementation
  peer/        # Peer identity helpers
```

## Requirements
- Go 1.22+
- Windows/macOS/Linux

## Quick Start
```go
package main

import (
  "context"
  "fmt"
  "disktronet/internal/p2p/config"
)

func main() {
  ctx := context.Background()
  id, _ := config.NewIdentity(ctx, config.Options{Host: "localhost", Port: 9000, Type: "client"})
  fmt.Println("PeerID:", id.PeerID) // Base58BTC encoded
}
```

---

## Observability — Metrics

### What
- Pluggable metrics hooks for transport and relay layers.
- Transport hooks (`transport.TransportMetrics`): dials, STUN, UDP punch, relay fallback outcomes.
- Relay hooks (`relay.Metrics`): session lifecycle and bytes forwarded.

### Why
- Gain visibility into connection attempts, fallback rates, and traffic.
- Useful for debugging NAT behavior and capacity planning.

### How-To
```go
import (
  "fmt"
  "disktronet/internal/p2p/transport"
  "disktronet/internal/p2p/relay"
)

type myTransportMetrics struct{}
func (myTransportMetrics) DialAttempt(peer string)          { fmt.Println("dial_attempt", peer) }
func (myTransportMetrics) DialSuccess(mode string)          { fmt.Println("dial_success", mode) }
func (myTransportMetrics) DialFailure(mode string)          { fmt.Println("dial_failure", mode) }
func (myTransportMetrics) STUNQuery()                       { fmt.Println("stun_query") }
func (myTransportMetrics) STUNResult()                      { fmt.Println("stun_result") }
func (myTransportMetrics) PunchAttempt()                    { fmt.Println("punch_attempt") }
func (myTransportMetrics) PunchSuccess()                    { fmt.Println("punch_success") }
func (myTransportMetrics) PunchFailure()                    { fmt.Println("punch_failure") }
func (myTransportMetrics) RelayOpenSuccess()                { fmt.Println("relay_open_success") }
func (myTransportMetrics) RelayOpenFailure()                { fmt.Println("relay_open_failure") }

type myRelayMetrics struct{}
func (myRelayMetrics) SessionOpened()                       { fmt.Println("relay_session_opened") }
func (myRelayMetrics) SessionClosed()                       { fmt.Println("relay_session_closed") }
func (myRelayMetrics) BytesForwarded(n int)                 { fmt.Println("relay_bytes", n) }

func init() {
  transport.SetMetrics(myTransportMetrics{})
  relay.SetMetrics(myRelayMetrics{})
}
```

### Examples
- Integrate the metrics setters at program startup (e.g., in examples `main.go`).

### Troubleshooting
- No output: ensure you called `transport.SetMetrics(...)` and/or `relay.SetMetrics(...)` before dialing or opening sessions.
- High relay rate: review NAT detection and increase direct dial/punch timeouts if appropriate.

---

## Phase 1 — Identity & Discovery

### What
- Create/load peer identity from keystore.
- Broadcast presence via mDNS with TXT metadata.
- Bootstrap peers via static list and/or DNS.

### Why
- Standardized peer identity and metadata allow discovery and dialing without manual configuration.

### How-To
```go
import (
  "context"
  "net"
  "disktronet/internal/p2p/config"
  "disktronet/internal/p2p/discovery"
)

ctx := context.Background()
id, _ := config.NewIdentity(ctx, config.Options{Host: "localhost", Port: 9000, Type: "client"})

// mDNS advertise with TXT
txt := discovery.EncodeTXT(string(id.PeerID), id.Meta.NodeType, id.Meta.Port)
adv := discovery.NewZeroconfAdvertiserWithTXT("disktronode", id.Meta.Port, txt)
_ = adv.Start(ctx)
defer adv.Stop()

// Bootstrap (static + DNS)
_ = discovery.NewStaticBootstrap([]net.TCPAddr{{IP: net.ParseIP("192.0.2.1"), Port: 9000}})
_ = discovery.NewDNSBootstrap("seed.example.com", 9000)
```

### Configuration
- Keystore modes: `PEM` (default) or `RAW` seed, selectable via env/config.
- PeerID encoding: multiformats Base58BTC.
- Env:
  - `DISKTRONET_KEYSTORE` = `PEM` or `RAW`
  - `DISKTRONET_PEM_PATH`, `DISKTRONET_RAW_PATH`
  - `DISKTRONET_PASSPHRASE` (PEM)

### Troubleshooting
- mDNS not finding peers
  - Check firewall rules and local network segment.
  - Ensure the service type/name matches between Advertiser and Browser.

---

## Phase 2 — Transport & Connection Management

### What

### Why
- Efficient connection reuse, reduced lock contention, and resilient dialing.

### How-To
```go
import (
  "context"
  "net"
  "time"
  "disktronet/internal/p2p/transport"
)

cm := transport.NewConnManager(transport.ConnMgrOptions{
  MaxConnsPerPeer: 2,
  IdleTimeout:     2 * time.Minute,
  HeartbeatEvery:  20 * time.Second,
  DialTimeout:     7 * time.Second,
  BackoffMin:      500 * time.Millisecond,
  BackoffMax:      30 * time.Second,
  DialFunc: func(ctx context.Context, addr string) (net.Conn, error) {
    return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
  },
})
_ = cm.Start(context.Background())
defer cm.Stop(context.Background())

c, err := cm.Ensure(context.Background(), "peerID", "127.0.0.1:9000")
_ = c // use
```

### Troubleshooting
- Too many dials: always use `Ensure()`; it deduplicates concurrent attempts.
- Idle timeouts: tune `IdleTimeout` and `HeartbeatEvery`.

---

## Connection Manager — Escalation Policy

### What
- `ConnManager` provides connection pooling and ensures a live connection to a peer.
- Escalates via `NATOrchestrator`: Direct TCP → UDP hole punch → Relay.

### Why
- Prefer direct paths for performance, automatically fallback for reliability.

### How-To
```go
cm := transport.NewConnManager(transport.ConnMgrOptions{
  MaxConnsPerPeer: 2,
  DialTimeout: 5 * time.Second,
  Orchestrator: &transport.NATOrchestrator{
    TCPDial: func(ctx context.Context, addr string) (net.Conn, error) {
      return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
    },
    RelayClient: relay.TCPRelayClient{Addr: "127.0.0.1:9000"},
  },
  SelfID: "peerA",
})
if err := cm.Start(context.Background()); err != nil { panic(err) }
defer cm.Stop(context.Background())
c, err := cm.Ensure(context.Background(), "peerB", "host:port")
```

### Troubleshooting
- Fallback frequency high: check NAT detection, STUN servers, and relay health.
- Reconnect storms: tune `BackoffMin/Max` and `DialTimeout`.

---

## Env / Config Reference

### Keystores
- PEM: Provide a PEM-encoded key in environment or config to load identity.
- RAW seed: Provide a raw seed string; project supports both, selectable via config/env.

### PeerID encoding
- Uses multiformats/go-multibase with Base58BTC for `PeerID`.

### Relay flags
- `cmd/disktronet-relay`: `-addr`, `-idle`, `-maxframe`.

---

## Examples Index
- NAT punch demo: `go run ./examples/nat`
- Relay demo: `go run ./examples/relay`
- TLS echo demo: `go run ./examples/tls`
- ConnManager demo: `go run ./examples/connmanager`

## Security — TLS Handshake

### What
- Pluggable handshake abstraction (`transport.Handshake`) with a TLS implementation (`transport.TLSHandshake`).
- Wraps direct TCP connections (and can be used with relay-carried TCP) to secure streams.

### Why
- Encrypts traffic and authenticates endpoints (when configured with proper trust roots/ServerName).

### How-To
```go
import (
  "context"
  "crypto/tls"
  "net"
  "disktronet/internal/p2p/transport"
)

hs := transport.TLSHandshake{ClientTLS: &tls.Config{InsecureSkipVerify: true}} // dev only
o := transport.NATOrchestrator{
  TCPDial: func(ctx context.Context, addr string) (net.Conn, error) { return (&net.Dialer{}).DialContext(ctx, "tcp", addr) },
  Handshake: hs,
}
res, err := o.Connect(context.Background(), "self", "peer", "127.0.0.1:9000")
```

### Examples
- Run TLS echo demo: `go run ./examples/tls`

### Troubleshooting
- Certificate validation failures
  - For development, you may set `InsecureSkipVerify: true`. In production, configure `RootCAs` and `ServerName`.
- Handshake failure then fallback
  - `NATOrchestrator` closes the raw conn and continues to UDP punch/relay if TLS client wrapping fails.

---

## Phase 3 — NAT Traversal

### What
- Orchestrates connectivity in stages: Direct TCP → UDP hole punching → Relay fallback.
- Interfaces: `Rendezvous` and `HolePuncher` pluggable.

### Why
- Direct connectivity when possible, robust fallback otherwise.

### How-To
```go
import (
  "context"
  "net"
  "time"
  "disktronet/internal/p2p/transport"
  "disktronet/internal/p2p/relay"
)

o := transport.NATOrchestrator{
  TCPDial: func(ctx context.Context, addr string) (net.Conn, error) { return (&net.Dialer{}).DialContext(ctx, "tcp", addr) },
  Rendezvous:  transport.NewInMemoryRendezvous(),
  HolePunch:   transport.SimpleHolePuncher{},
  RelayClient: relay.InMemoryRelay{},
  DialTimeout:  7 * time.Second,
  PunchTimeout: 5 * time.Second,
}
res, err := o.Connect(context.Background(), "selfID", "peerID", "peer.addr:9000")
```

### Examples
- Run UDP hole punch demo: `go run ./examples/nat`

### Troubleshooting
- Symmetric NATs may block punching → rely on relay fallback.
- Ensure both peers can reach the rendezvous coordinator.

---

## Phase 4 — Relay

### What
- Lightweight circuit relay for forwarding between peers when direct paths fail.
- In-memory reference implementation for demos/tests.

### Why
- Guarantees connectivity across restrictive networks; enables graceful degradation.

### How-To
```go
import (
  "context"
  "disktronet/internal/p2p/relay"
)

r := relay.InMemoryRelay{}
// Peer A
go func(){ sA, _ := r.Open(context.Background(), "peerB"); _ = sA.Send([]byte("hi")) }()
// Peer B
sB, _ := r.Open(context.Background(), "peerB")
msg, _ := sB.Recv() // "hi"
```

### Examples
- Run TCP relay fallback demo: `go run ./examples/relay`
- Run relay server binary:
  - Build: `go build -o bin/disktronet-relay ./cmd/disktronet-relay`
  - Run: `./bin/disktronet-relay -addr :9000 -idle 60s -maxframe 8388608`
  - Client tuning:
    - `relay.TCPRelayClient{Addr: "host:9000", KeepaliveEvery: 30 * time.Second, MaxFrame: 8<<20}`

### Troubleshooting
- Pairing issues: ensure both sides call `Open` with the same `destPeer` and share the same relay instance.
- Buffering: in-memory relay has a bounded buffer; apply backpressure or increase capacity in production implementations.

---


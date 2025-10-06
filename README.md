# DisktroNet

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

### Troubleshooting
- Pairing issues: ensure both sides call `Open` with the same `destPeer` and share the same relay instance.
- Buffering: in-memory relay has a bounded buffer; apply backpressure or increase capacity in production implementations.

---

## Testing
- Run all tests: `go test ./...`
- On Windows, race detector requires CGO: install a C toolchain and set `CGO_ENABLED=1` to run `go test -race ./...`.

## Roadmap

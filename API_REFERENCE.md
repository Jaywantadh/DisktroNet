# DisktroNet API Reference

This reference lists key exported types, functions, and methods with file locations and brief descriptions.

Note: This focuses on public-facing API in internal packages for the project. Paths are relative to repo root.

---

## internal/p2p/transport/

- File: `internal/p2p/transport/connmgr.go`
  - Type: `ConnectionManager`
    - Methods:
      - `Start(ctx context.Context) error` — start background tasks.
      - `Stop(ctx context.Context) error` — stop and close all peers.
      - `Ensure(ctx, peerID, addr) (net.Conn, error)` — return or establish a live connection to `peerID` at `addr`.
      - `RegisterInbound(ctx, c net.Conn, peerID string)` — register an inbound accepted connection.
      - `ClosePeer(peerID string) error` — close and remove peer.
      - `Stats() Stats` — returns counts for peers, live connections, reconnects.
  - Type: `ConnMgrOptions`
    - Fields: `MaxConnsPerPeer`, `IdleTimeout`, `HeartbeatEvery`, `DialTimeout`, `BackoffMin`, `BackoffMax`, `WarmPeers`, `DialFunc`, `Handshake`, `Orchestrator`, `SelfID`.
  - Func: `NewConnManager(opts ConnMgrOptions) *ConnManager`

- File: `internal/p2p/transport/nat_orchestrator.go`
  - Type: `Rendezvous`
    - `Exchange(ctx, selfID, peerID, selfAddr) (peerPublicAddr string, err error)` — publish/receive UDP endpoint.
  - Type: `ConnectMode`
    - Consts: `ConnectDirectTCP`, `ConnectUDPHole`, `ConnectRelay`.
  - Type: `ConnectResult`
    - Fields: `Mode ConnectMode`, `Conn net.Conn`, `Relay relay.Session`.
  - Type: `NATOrchestrator`
    - Fields: `TCPDial`, `STUN`, `HolePunch`, `Rendezvous`, `RelayClient`, `Handshake`, `Detector`, `DialTimeout`, `PunchTimeout`, `UDPLocalAddr`.
    - Method: `Connect(ctx, selfID, peerID, peerTCPAddr string) (ConnectResult, error)` — attempts Direct → UDP punch → Relay.

- File: `internal/p2p/transport/handshake.go`
  - Type: `Handshake`
    - `Client(raw net.Conn) (net.Conn, error)` — wrap client side (e.g., TLS).
    - `Server(raw net.Conn) (net.Conn, error)` — optional server-side wrapper.
  - Type: `TLSHandshake`
    - Fields: `ClientTLS *tls.Config`, `ServerTLS *tls.Config`.
    - Methods: `Client(raw)`, `Server(raw)`.

- File: `internal/p2p/transport/udppunch.go`
  - Type: `UDPHolePuncher`
    - Fields: `Attempts`, `Interval`, `ReadTimeout`.
    - Method: `Punch(ctx, localAddr, peerAddr string) error` — attempts UDP hole punching.

- File: `internal/p2p/transport/nat_detect.go`
  - Type: `NATType` — `NATUnknown`, `NATConeLike`, `NATSymmetric`.
  - Type: `NATDetector`
    - Fields: `Servers []string`, `Attempts int`, `Timeout time.Duration`.
    - Method: `Detect(ctx) (NATType, map[string]*net.UDPAddr, error)` — multi-STUN heuristic.

- File: `internal/p2p/transport/stun.go`
  - Type: `STUNClient`
    - Field: `ServerAddr string`.
    - Method: `ExternalIP(ctx) (net.IP, error)` — STUN binding request.

- File: `internal/p2p/transport/session_conn.go`
  - Func: `NewSessionConn(s relay.Session) net.Conn` — adapts a `relay.Session` to `net.Conn`.

- File: `internal/p2p/transport/metrics.go`
  - Type: `TransportMetrics`
    - Methods: `DialAttempt`, `DialSuccess`, `DialFailure`, `STUNQuery`, `STUNResult`, `PunchAttempt`, `PunchSuccess`, `PunchFailure`, `RelayOpenSuccess`, `RelayOpenFailure`.
  - Vars/Funcs: `var Metrics TransportMetrics`, `SetMetrics(m TransportMetrics)`.

---

## internal/p2p/relay/

- File: `internal/p2p/relay/relay.go`
  - Type: `Session`
    - Methods: `Send([]byte) error`, `Recv() ([]byte, error)`, `Close() error`.
  - Type: `CircuitRelay`
    - Method: `Open(ctx context.Context, destPeer string) (Session, error)`.

- File: `internal/p2p/relay/tcp_relay.go`
  - Type: `TCPRelayServer`
    - Fields: `Addr string`, `IdleTimeout time.Duration`, `MaxFrame uint32`.
    - Methods: `Start() error`, `AddrString() string`, `Close() error`.
  - Type: `TCPRelayClient`
    - Fields: `Addr`, `IdleTimeout`, `KeepaliveEvery`, `MaxFrame`.
    - Method: `Open(ctx, destPeer) (Session, error)`.
  - Internal helpers:
    - `bridgePair(a, b net.Conn, idle, max)` — bidirectional forwarding and metrics.
    - `bridgeOne(src, dst, idle, max, onClose)` — one direction forwarding.
    - `readFrame`, `writeFrame` — binary framing helpers.

- File: `internal/p2p/relay/metrics.go`
  - Type: `Metrics`
    - Methods: `SessionOpened`, `SessionClosed`, `BytesForwarded(int)`.
  - Vars/Funcs: `relay.metrics Metrics`, `relay.SetMetrics(m Metrics)`.

- File: `internal/p2p/relay/inmemory.go`
  - Type: `InMemoryRelay` (test/development helper)
    - Method: `Open(ctx, destPeer) (Session, error)` — pairs sessions in-memory.

---

## internal/p2p/discovery/

- Files: `bootstrap.go`, `mdns.go`, etc.
  - Functions and types for local discovery (mDNS) and bootstrapping. Tests demonstrate usage.

---

## internal/p2p/peer/

- Files: `keystore.go`, `peer.go`
  - Peer identity loading and PeerID utilities.

---

## cmd/

- File: `cmd/disktronet-relay/main.go`
  - Flags: `-addr`, `-idle`, `-maxframe`.
  - Starts `TCPRelayServer` and logs bound address; graceful shutdown on SIGINT/SIGTERM.

---

## examples/

- `examples/nat/` — UDP hole punching demo.
- `examples/relay/` — Relay fallback demo.
- `examples/tls/` — TLS handshake demo over direct TCP.
- `examples/connmanager/` — `ConnManager` usage with escalation policy.

---

## Tests (selected)

- `internal/p2p/transport/tls_handshake_test.go` — TLS handshake over local TLS listener.
- `internal/p2p/transport/udppunch_test.go` — UDP punching loopback.
- `internal/p2p/relay/tcp_relay_test.go` — Pairing and message exchange via relay.

---

## Notes

- Many packages are under `internal/` and intended for use within this repository or controlled builds.
- Metrics are no-ops by default; set your implementations via `transport.SetMetrics()` and `relay.SetMetrics()`.

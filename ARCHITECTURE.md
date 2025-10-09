# DisktroNet Architecture

## Overview
DisktroNet is a modular P2P connectivity toolkit that provides identity, discovery, transport orchestration (Direct TCP → UDP hole punching → Relay), a TCP-based relay, and extensibility hooks for security (TLS) and observability (metrics).

Key packages:
- `internal/p2p/peer/`: Peer identity and basic peer models.
- `internal/p2p/discovery/`: Local discovery (e.g., mDNS) and bootstrapping utilities.
- `internal/p2p/transport/`: Connection orchestration, NAT traversal, connection management, security, and metrics.
- `internal/p2p/relay/`: Simple TCP relay server and client implementing a framed bidirectional session.
- `examples/`: Small runnable demos.
- `cmd/disktronet-relay/`: Standalone relay server binary.

## High-Level Data Flow
```mermaid
flowchart LR
A[ConnManager] -- Ensure --> B[NATOrchestrator]
B -- try --> C[Direct TCP]
B -- else --> D[UDP Punch]
B -- else --> E[Relay]
C -- optional TLS --> F[Secure Conn]
D -- returns --> G[Punched UDP Path]
E -- returns --> H[relay.Session]
H -- adapter --> F[Secure Conn]
```

- `ConnManager` owns per-peer connection pooling and liveness.
- `NATOrchestrator` selects a connectivity mode in order of preference.
- `TLSHandshake` can wrap direct TCP connections.
- Relay returns a `Session` that can be adapted to `net.Conn` when streams are required.

## Packages and Responsibilities

### internal/p2p/transport/
- `connmgr.go`: ConnectionManager with per-peer pools, heartbeat, backoff, and Ensure() deduplication.
- `nat_orchestrator.go`: Orchestrates Direct TCP, UDP hole punching, then Relay fallback. Integrates optional `Handshake`, `STUNClient`, and `NATDetector`.
- `udppunch.go`: UDP hole punching primitive (fire-and-forget, best effort).
- `handshake.go`: Pluggable handshake interface with TLS implementation.
- `session_conn.go`: Adapter from `relay.Session` to `net.Conn` for stream-based usage.
- `stun.go`: External IP discovery via STUN.
- `nat_detect.go`: Multi-STUN heuristic to classify NAT as cone-like vs symmetric.
- `metrics.go`: Metrics hooks (no-op by default) for observability.

### internal/p2p/relay/
- `tcp_relay.go`: TCP relay server that pairs clients by `destPeer` and forwards framed messages. Client implements `Session`.
- `metrics.go`: Relay metrics hooks (session lifecycle, bytes forwarded).

### internal/p2p/discovery/
- Discovery utilities for finding peers (e.g., mDNS) and bootstrap.

### internal/p2p/peer/
- Peer identity and utility types.

### cmd/disktronet-relay/
- `main.go`: CLI to run the TCP relay server with flags.

### examples/
- `nat/`: UDP hole punching demo.
- `relay/`: Using relay fallback demo.
- `tls/`: TLS handshake over direct TCP.
- `connmanager/`: End-to-end usage of `ConnManager` with escalation policy.

## Framing and Control (Relay)
- Frames are `uint32` big-endian length prefix + payload.
- Control opcodes:
  - `0x01`: data
  - `0x02`: ping
  - `0x03`: pong
  - `0x04`: close

## NAT Strategy
- Prefer direct TCP for simplicity and performance.
- Attempt UDP hole punching using rendezvous to exchange addresses.
- Use relay as a reliable fallback.
- Optional NAT detection: skip punching when `NATSymmetric` is detected.

## Security
- `Handshake` abstraction allows TLS or other protocols.
- `TLSHandshake` wraps client connections via `tls.Config`.

## Observability
- Transport metrics:
  - Dials, STUN queries/results, punch attempts/success/failure, relay open success/failure.
- Relay metrics:
  - Session opened/closed, bytes forwarded.

## Concurrency Model
- ConnManager uses sharded maps to reduce lock contention.
- Per-peer connection state managed under a `peerConn` with locking and backoff.
- Relay uses per-connection goroutines and pairs two conns, forwarding bytes in both directions.

## Extensibility Points
- Provide custom `Handshake`.
- Provide custom `TransportMetrics` and `relay.Metrics`.
- Swap `Rendezvous` and `HolePuncher` implementations for different environments.

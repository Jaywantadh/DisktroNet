# DisktroNet Specification

Version: 0.1 (2025-10-10)

## 1. Scope
DisktroNet specifies a minimal peer connectivity stack offering direct TCP connections, UDP hole punching, and TCP-based relay fallback, with pluggable handshake (TLS) and observability hooks. This specification defines normative behavior of the orchestrator, relay protocol, punching, and connection management.

Keywords: MUST, SHOULD, MAY follow RFC 2119 semantics.

## 2. Terminology
- Peer: An endpoint identified by a `PeerID` string.
- Session: A bidirectional framed stream between two peers carried by the relay.
- Rendezvous: Coordination service exchanging public UDP endpoints.

## 3. Connectivity Orchestration
Component: `NATOrchestrator` (`internal/p2p/transport/nat_orchestrator.go`)

3.1 Modes
- ConnectDirectTCP: direct TCP `net.Conn`.
- ConnectUDPHole: UDP path established (no stream abstraction returned).
- ConnectRelay: relay `Session`.

3.2 Algorithm
- The orchestrator MUST attempt in order:
  1) Direct TCP connect to `peerTCPAddr`. If `Handshake` is provided, wrap the client side. On handshake failure, close the raw connection and proceed.
  2) If `Rendezvous` and `HolePuncher` are set, attempt UDP hole punching. If `Detector` output is `NATSymmetric`, the orchestrator SHOULD skip punching.
  3) If `RelayClient` is set, open a relay session to `peerID`.
- A per-attempt context timeout SHOULD be applied if `DialTimeout`/`PunchTimeout` are set.

3.3 Results
- On success, return `ConnectResult` with `Mode` and either `Conn` (for direct) or `Relay` (for relay).
- On failure, return a non-nil error.

3.4 Observability
- The orchestrator SHOULD emit metrics for dial attempt/success/failure, STUN query/result, punch attempt/success/failure, and relay open success/failure.

## 4. UDP Hole Punching
Component: `UDPHolePuncher` (`internal/p2p/transport/udppunch.go`)

4.1 Behavior
- The puncher MUST send repeated UDP packets to the peer’s published address for up to `Attempts` times with `Interval` spacing.
- The puncher SHOULD listen for a reciprocal packet within `ReadTimeout` on each attempt.
- Successful punching returns nil; timeout returns error.

4.2 Rendezvous
- `Rendezvous.Exchange(selfID, peerID, selfUDP)` MUST return the peer’s published UDP address.

## 5. Relay Protocol
Component: `TCPRelayServer` and `TCPRelayClient` (`internal/p2p/relay/tcp_relay.go`)

5.1 Transport
- TCP sockets with binary framing: `uint32` length prefix (big endian), then payload.
- Maximum frame size: `MaxFrame` (default 8 MiB). Frames larger than `MaxFrame` MUST be rejected with error.

5.2 Handshake
- Client MUST send a single initial frame containing `destPeer` (UTF-8) to identify the target.
- Server MUST pair two clients with the same `destPeer` and start bidirectional bridging.

5.3 Opcodes (Session)
- First payload byte is an opcode when using the session stream:
  - `0x01`: data, remainder is application data.
  - `0x02`: ping; receiver SHOULD respond with `0x03`.
  - `0x03`: pong; ignored.
  - `0x04`: close; receiver SHOULD close.

5.4 Keepalive
- When `KeepaliveEvery > 0`, client SHOULD send `0x02` (ping) if there’s no traffic for that duration.

5.5 Idle Timeout
- If `IdleTimeout > 0`, server SHOULD apply read deadlines.

5.6 Observability
- Server SHOULD emit `SessionOpened`, `BytesForwarded`, and `SessionClosed`.

## 6. Security (Handshake)
Component: `Handshake` (`internal/p2p/transport/handshake.go`)

6.1 Interface
- `Client(raw net.Conn) (net.Conn, error)` MUST return a wrapped stream or an error.
- `Server(raw net.Conn) (net.Conn, error)` MAY be a no-op if the server uses a TLS listener.

6.2 TLSHandshake
- `ClientTLS` config MAY set `InsecureSkipVerify` for development only. In production, clients MUST configure trusted roots and `ServerName`.

## 7. Connection Management
Component: `ConnManager` (`internal/p2p/transport/connmgr.go`)

7.1 Ensure Semantics
- `Ensure(peerID, addr)` MUST return a live `net.Conn`, opening one if necessary.
- Concurrent `Ensure()` for the same peer MUST be de-duplicated.
- Connections MUST be pooled up to `MaxConnsPerPeer`.

7.2 Backoff
- Dial retries MUST use exponential backoff with jitter, bounded by `BackoffMin` and `BackoffMax`.

7.3 Heartbeat
- If `HeartbeatEvery > 0`, manager SHOULD periodically set read deadlines to detect half-open connections.

## 8. NAT Detection
Component: `NATDetector` (`internal/p2p/transport/nat_detect.go`)

8.1 Heuristic
- Query multiple STUN servers; if mapped address differs across servers, classify as `NATSymmetric`; otherwise `NATConeLike`.

8.2 Integration
- Orchestrator SHOULD skip punching when `NATSymmetric` is detected.

## 9. Observability Contracts
- Transport metrics MUST be safe to call frequently and from multiple goroutines.
- Relay metrics MUST be invoked exactly once per session open/close; bytes forwarded SHOULD reflect payload size.

## 10. Error Semantics
- All exported functions return standard Go `error` values on failure.
- Timeouts should use context deadlines or net read deadlines where applicable.

## 11. Compatibility
- Frame format and opcodes are wire-level and MUST remain backward compatible across minor versions.

## 12. Security Considerations
- TLS or other authenticated handshakes SHOULD be used in production to prevent MITM.
- Rendezvous endpoints SHOULD be authenticated/authorized to avoid poisoning.

## 13. Extensibility
- Alternate `Handshake`, `Rendezvous`, and `HolePuncher` implementations MAY be supplied.
- Additional metrics backends MAY be integrated via `SetMetrics()`.

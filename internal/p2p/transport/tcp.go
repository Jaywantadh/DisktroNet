package transport

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"
)

// Dialer dials outbound connections.
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

// Listener accepts inbound connections.
type Listener interface {
	Accept() (net.Conn, error)
	Close() error
	Addr() net.Addr
}

// TLSConfigProvider returns a TLS config for secure connections.
type TLSConfigProvider interface {
	ClientConfig() *tls.Config
	ServerConfig() *tls.Config
}

// TCPTransport provides secure TCP dial and listen with liveness.
type TCPTransport struct {
	Dialer     Dialer
	TLS        TLSConfigProvider
	KeepAlive  time.Duration
}

func (t *TCPTransport) Dial(ctx context.Context, addr string) (net.Conn, error) {
	raw, err := t.Dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if t.TLS == nil {
		return raw, nil
	}
	cfg := t.TLS.ClientConfig()
	conn := tls.Client(raw, cfg)
	deadline := time.Now().Add(10 * time.Second)
	if err := conn.SetDeadline(deadline); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("set deadline: %w", err)
	}
	if err := conn.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("tls handshake: %w", err)
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

// Listen listens on addr and wraps accepted connections with TLS if configured.
func (t *TCPTransport) Listen(addr string) (Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	if t.TLS == nil {
		return ln, nil
	}
	cfg := t.TLS.ServerConfig()
	return tls.NewListener(ln, cfg), nil
}

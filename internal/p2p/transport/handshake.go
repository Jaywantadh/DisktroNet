package transport

import (
	"crypto/tls"
	"net"
)

// Handshake abstracts client/server connection wrapping (TLS/Noise).
type Handshake interface {
	Client(rawConn net.Conn) (net.Conn, error)
	Server(rawConn net.Conn) (net.Conn, error)
}

// TLSHandshake uses TLS configs to wrap connections.
type TLSHandshake struct {
	ClientTLS *tls.Config
	ServerTLS *tls.Config
}

func (h TLSHandshake) Client(raw net.Conn) (net.Conn, error) {
	if h.ClientTLS == nil {
		return raw, nil
	}
	return tls.Client(raw, h.ClientTLS), nil
}

func (h TLSHandshake) Server(raw net.Conn) (net.Conn, error) {
	// In most cases, the server listener is already a tls.Listener.
	// If not, and ServerTLS is set, you can wrap per-connection here.
	if h.ServerTLS == nil {
		return raw, nil
	}
	// Not wrapping here to avoid double-wrapping; caller should use tls.NewListener.
	return raw, nil
}

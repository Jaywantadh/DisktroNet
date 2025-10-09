package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"disktronet/internal/p2p/transport"
)

func main() {
	// Start a TLS echo server (self-signed for demo)
	cert, _ := tls.X509KeyPair([]byte(testCertPEM), []byte(testKeyPEM))
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil { panic(err) }
	defer ln.Close()
	go func(){
		for {
			c, err := ln.Accept()
			if err != nil { return }
			go func(conn net.Conn){
				defer conn.Close()
				buf := make([]byte, 5)
				if _, err := conn.Read(buf); err == nil { _, _ = conn.Write(buf) }
			}(c)
		}
	}()

	hs := transport.TLSHandshake{ClientTLS: &tls.Config{InsecureSkipVerify: true}}
	o := transport.NATOrchestrator{
		TCPDial: func(ctx context.Context, addr string) (net.Conn, error) { return (&net.Dialer{}).DialContext(ctx, "tcp", addr) },
		Handshake: hs,
		DialTimeout: 3 * time.Second,
	}
	ctx := context.Background()
	res, err := o.Connect(ctx, "self", "peer", ln.Addr().String())
	if err != nil { panic(err) }
	defer res.Conn.Close()
	_, _ = res.Conn.Write([]byte("hello"))
	buf := make([]byte, 5)
	_, _ = res.Conn.Read(buf)
	fmt.Println("echo:", string(buf))
}

// Minimal embedded self-signed certs for demo only.
const testCertPEM = `-----BEGIN CERTIFICATE-----
MIIBtTCCAVugAwIBAgIQKc7N4d5W+q5U4Cw9bcXz7TAKBggqhkjOPQQDAjASMRAw
DgYDVQQDEwdsb2NhbGhvc3QwHhcNMjUwMTAxMDAwMDAwWhcNMjYwMTAxMDAwMDAw
WjASMRAwDgYDVQQDEwdsb2NhbGhvc3QwWTATBgcqhkjOPQIBBggqhkjOPQMBBwNC
AAR9j8gVcMZJxQ+0t9iCEqAq3QxBZpVJb0cXQ1sE3m8q4Qy0Sx47kX1o3kQZ1VgO
m9n3Q4Cw0T0nIzX4s+5q3l3Yo0kwRzAOBgNVHQ8BAf8EBAMCA6gwEwYDVR0lBAww
CgYIKwYBBQUHAwEwHwYDVR0jBBgwFoAUxk9t6Q9vR4e6s9ep5c8k8+3cNA0wCgYI
KoZIzj0EAwIDSQAwRgIhAKQ2bAegU9c4D9HJA+2xXc63s9IR+eW7j0C3Gm2bT2xq
AiEAq1qGxvUj3mQrmP5tS5Z4M6u1P2f0F6Cz4QxkR1O8tSQ=
-----END CERTIFICATE-----`

const testKeyPEM = `-----BEGIN EC PRIVATE KEY-----
MHcCAQEEIPqOZ1vQ1D2C7F3o8NfGv9Tj2D2lDrMTCc3wT+dzPjOToAoGCCqGSM49
AwEHoUQDQgAEfY/IFXDGScUPtLfYghKgKt0MQWaVSW9HF0NbBN5vKuEMtEseO5F9
aN5EGdVYDpvd90OAsNE9JyM1+LPuat5d2A==
-----END EC PRIVATE KEY-----`

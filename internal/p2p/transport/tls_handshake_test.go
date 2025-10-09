package transport

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"testing"
	"time"
)

func genSelfSignedCert(t *testing.T) (tls.Certificate, *tls.Config) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil { t.Fatalf("key: %v", err) }
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil { t.Fatalf("cert: %v", err) }
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil { t.Fatalf("pair: %v", err) }
	serverTLS := &tls.Config{Certificates: []tls.Certificate{cert}}
	return cert, serverTLS
}

func TestTLSHandshake_DirectTCP(t *testing.T) {
	_, serverTLS := genSelfSignedCert(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", serverTLS)
	if err != nil { t.Fatalf("listen: %v", err) }
	defer ln.Close()

	// Server echo goroutine
	done := make(chan error, 1)
	go func(){
		c, err := ln.Accept()
		if err != nil { done <- err; return }
		defer c.Close()
		buf := make([]byte, 5)
		if _, err := c.Read(buf); err != nil { done <- err; return }
		_, err = c.Write(buf)
		done <- err
	}()

	hs := TLSHandshake{ClientTLS: &tls.Config{InsecureSkipVerify: true}}
	o := NATOrchestrator{
		TCPDial: func(ctx context.Context, addr string) (net.Conn, error) { return (&net.Dialer{}).DialContext(ctx, "tcp", addr) },
		Handshake: hs,
		DialTimeout: 3 * time.Second,
	}
	ctx := context.Background()
	res, err := o.Connect(ctx, "self", "peer", ln.Addr().String())
	if err != nil { t.Fatalf("connect: %v", err) }
	if res.Mode != ConnectDirectTCP || res.Conn == nil { t.Fatalf("expected direct tcp with conn, got %#v", res) }
	defer res.Conn.Close()

	if _, err := res.Conn.Write([]byte("hello")); err != nil { t.Fatalf("write: %v", err) }
	buf := make([]byte, 5)
	if _, err := res.Conn.Read(buf); err != nil { t.Fatalf("read: %v", err) }
	if string(buf) != "hello" { t.Fatalf("echo mismatch: %q", buf) }
	if err := <-done; err != nil { t.Fatalf("server err: %v", err) }
}

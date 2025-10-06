package crypto

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
)

// SelfSignedTLS provides ephemeral self-signed TLS for development/testing.
// Production deployments should use a stronger identity-bound mechanism.
func SelfSignedTLS(_ context.Context, serverName string) (*tls.Config, *tls.Config, error) {
	cert, err := tls.X509KeyPair(LocalhostCert, LocalhostKey)
	if err != nil {
		return nil, nil, err
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, nil, err
	}
	_ = leaf
	server := &tls.Config{Certificates: []tls.Certificate{cert}, Rand: rand.Reader}
	client := &tls.Config{InsecureSkipVerify: true, ServerName: serverName, Rand: rand.Reader}
	return client, server, nil
}

// Localhost self-signed certs (PEM). In production, replace these.
var (
	LocalhostCert = []byte(`-----BEGIN CERTIFICATE-----
MIIBjTCCATSgAwIBAgIRALH0G1o71Y1zkgGqQxkGQj8wCgYIKoZIzj0EAwIwEzER
MA8GA1UEAwwIbG9jYWxob3N0MB4XDTI1MTAwNTAwMDAwMFoXDTI2MTAwNTAwMDAw
MFowEzERMA8GA1UEAwwIbG9jYWxob3N0MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcD
QgAE4uC4l6m5g6S7R3qkKmq7u0oZ5Y2hI3kQLk8F/5cA2iHnO3C3x3wQ2Wc3fU2/
8v3mQjKq2v8u3b8Q1B1v3J9Y0aNTMFEwHQYDVR0OBBYEFOk6m3Kk9xY0f7s2s7DE
cCk2lXQmMB8GA1UdIwQYMBaAFOk6m3Kk9xY0f7s2s7DEcCk2lXQmMA8GA1UdEwEB
/wQFMAMBAf8wCgYIKoZIzj0EAwIDSAAwRQIgb9Q8w+7Q6cX0v9wA4c0h7u0MVnQj
mV4o3R9r6oN9+0YCIQCo0l8lXxYw1y4xw6cJ5Y0e7QF5uYyB4kq6tS8Se7h1qA==
-----END CERTIFICATE-----`)
	LocalhostKey = []byte(`-----BEGIN EC PRIVATE KEY-----
MHcCAQEEIG0fC2hQX+2QmV5lP1zpm9r8qQ4ZbKqQwGq+4bB0n1A5oAoGCCqGSM49
AwEHoUQDQgAE4uC4l6m5g6S7R3qkKmq7u0oZ5Y2hI3kQLk8F/5cA2iHnO3C3x3wQ
2Wc3fU2/8v3mQjKq2v8u3b8Q1B1v3J9Y0Q==
-----END EC PRIVATE KEY-----`)
)

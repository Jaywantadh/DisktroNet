package relay

import "context"

// CircuitRelay provides a lightweight relay mechanism between peers.
type CircuitRelay interface {
	Open(ctx context.Context, destPeer string) (Session, error)
}

// Session models a relay session lifecycle.
type Session interface {
	Send([]byte) error
	Recv() ([]byte, error)
	Close() error
}

// PlaceholderRelay is a minimal no-op implementation.
type PlaceholderRelay struct{}

func (PlaceholderRelay) Open(ctx context.Context, destPeer string) (Session, error) {
	return placeholderSession{}, nil
}

type placeholderSession struct{}

func (placeholderSession) Send(p []byte) error { return nil }
func (placeholderSession) Recv() ([]byte, error) { return nil, nil }
func (placeholderSession) Close() error { return nil }

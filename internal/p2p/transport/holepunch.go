package transport

import "context"

// HolePuncher performs UDP hole punching. This is a placeholder for future implementation.
type HolePuncher interface {
	Punch(ctx context.Context, localAddr, remoteAddr string) error
}

// SimpleHolePuncher is a no-op placeholder.
type SimpleHolePuncher struct{}

func (SimpleHolePuncher) Punch(ctx context.Context, localAddr, remoteAddr string) error {
	// TODO: Implement coordinated hole punching using a rendezvous/coordination server.
	return nil
}

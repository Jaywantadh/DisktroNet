package transport

import (
	"context"
	"sync"
)

// InMemoryRendezvous is a simple coordinator for exchanging public endpoints between peers.
// Note: This is only suitable for demos/tests. Use a real service for production.
type InMemoryRendezvous struct {
	mu   sync.Mutex
	wait map[string]chan string // key: pair(self,peer), value: addr channel
}

func NewInMemoryRendezvous() *InMemoryRendezvous {
	return &InMemoryRendezvous{wait: make(map[string]chan string)}
}

// Exchange shares selfAddr under (selfID, peerID) and returns the peer's addr when available.
// selfAddr may be empty; the other side can still proceed if it only needs to advertise its own.
func (r *InMemoryRendezvous) Exchange(ctx context.Context, selfID, peerID string, selfAddr string) (string, error) {
	keySelf := selfID + "->" + peerID
	keyPeer := peerID + "->" + selfID

	r.mu.Lock()
	chSelf, ok := r.wait[keySelf]
	if !ok {
		chSelf = make(chan string, 1)
		r.wait[keySelf] = chSelf
	}
	chPeer, ok := r.wait[keyPeer]
	if !ok {
		chPeer = make(chan string, 1)
		r.wait[keyPeer] = chPeer
	}
	r.mu.Unlock()

	// Publish our addr if provided
	if selfAddr != "" {
		select {
		case chSelf <- selfAddr:
		default:
		}
	}
	// Wait for peer's addr with context
	select {
	case addr := <-chPeer:
		return addr, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

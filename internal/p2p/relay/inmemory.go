package relay

import (
	"context"
	"errors"
	"sync"
)

type pairKey struct{ a, b string }

type broker struct {
	mu   sync.Mutex
	wait map[pairKey]chan *memSession
}

var defaultBroker = &broker{wait: make(map[pairKey]chan *memSession)}

type InMemoryRelay struct{}

func (InMemoryRelay) Open(ctx context.Context, destPeer string) (Session, error) {
	return defaultBroker.open(ctx, destPeer)
}

func (b *broker) open(ctx context.Context, dest string) (Session, error) {
	// For in-memory relay, we don't know the caller's ID here; assume caller will be paired by symmetrical Open calls.
	// We treat each dest as a rendezvous bucket.
	key := pairKey{a: "", b: dest}
	b.mu.Lock()
	ch, ok := b.wait[key]
	if !ok {
		ch = make(chan *memSession, 1)
		b.wait[key] = ch
		// First opener: create a session and wait for peer
		s := newMemSession()
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			b.mu.Lock(); delete(b.wait, key); b.mu.Unlock()
			return nil, ctx.Err()
		case peer := <-ch:
			// pair the two sessions
			linkSessions(s, peer)
			return s, nil
		}
	}
	// Second opener: create session and deliver to waiter
	s := newMemSession()
	delete(b.wait, key)
	b.mu.Unlock()
	ch <- s
	return s, nil
}

type memSession struct {
	in   chan []byte
	out  chan []byte
	once sync.Once
	mu   sync.Mutex
	closed bool
}

func newMemSession() *memSession {
	return &memSession{in: make(chan []byte, 16), out: make(chan []byte, 16)}
}

func linkSessions(a, b *memSession) {
	// cross-wire
	a.out = b.in
	b.out = a.in
}

func (s *memSession) Send(p []byte) error {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed { return errors.New("session closed") }
	buf := make([]byte, len(p))
	copy(buf, p)
	select {
	case s.out <- buf:
		return nil
	default:
		return errors.New("relay buffer full")
	}
}

func (s *memSession) Recv() ([]byte, error) {
	m, ok := <-s.in
	if !ok { return nil, errors.New("session closed") }
	return m, nil
}

func (s *memSession) Close() error {
	s.once.Do(func(){
		s.mu.Lock(); s.closed = true; s.mu.Unlock()
		close(s.in)
	})
	return nil
}

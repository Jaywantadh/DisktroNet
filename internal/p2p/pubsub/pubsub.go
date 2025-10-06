package pubsub

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// Message represents a pubsub message with deduplication-friendly ID.
type Message struct {
	ID      uuid.UUID
	Topic   string
	Payload []byte
}

// Handler handles incoming messages for a subscription.
type Handler func(ctx context.Context, msg Message)

// Broker is a simple topic-based pubsub broker with deduplication.
type Broker struct {
	mu       sync.RWMutex
	subs     map[string][]Handler
	seen     map[uuid.UUID]struct{}
}

func NewBroker() *Broker {
	return &Broker{
		subs: make(map[string][]Handler),
		seen: make(map[uuid.UUID]struct{}),
	}
}

func (b *Broker) Subscribe(topic string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs[topic] = append(b.subs[topic], h)
}

func (b *Broker) Publish(ctx context.Context, topic string, payload []byte) {
	msg := Message{ID: uuid.New(), Topic: topic, Payload: payload}
	b.mu.RLock()
	if _, ok := b.seen[msg.ID]; ok {
		b.mu.RUnlock()
		return
	}
	b.mu.RUnlock()

	b.mu.Lock()
	b.seen[msg.ID] = struct{}{}
	handlers := append([]Handler(nil), b.subs[topic]...)
	b.mu.Unlock()

	for _, h := range handlers {
		// Non-blocking fanout with goroutines is possible; keep simple here.
		h(ctx, msg)
	}
}

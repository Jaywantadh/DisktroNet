package transport

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"disktronet/internal/p2p/relay"
)

type fakeRendezvous struct {
	pub string
	err error
}

func (f fakeRendezvous) Exchange(ctx context.Context, selfID, peerID string, selfAddr string) (string, error) {
	return f.pub, f.err
}

type fakeHolePunch struct{ err error }

func (f fakeHolePunch) Punch(ctx context.Context, localAddr, remoteAddr string) error { return f.err }

type fakeRelay struct{ openErr error }
type fakeSession struct{}

func (fakeSession) Send(p []byte) error   { return nil }
func (fakeSession) Recv() ([]byte, error) { return nil, nil }
func (fakeSession) Close() error          { return nil }

func (f fakeRelay) Open(ctx context.Context, destPeer string) (relay.Session, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}
	return fakeSession{}, nil
}

func TestOrchestrator_DirectTCP(t *testing.T) {
	ctx := context.Background()
	o := NATOrchestrator{
		TCPDial: func(ctx context.Context, addr string) (net.Conn, error) {
			c1, c2 := net.Pipe()
			_ = c2.Close()
			return c1, nil
		},
		DialTimeout: time.Second,
	}
	res, err := o.Connect(ctx, "self", "peer", "ignored")
	if err != nil || res.Mode != ConnectDirectTCP || res.Conn == nil {
		t.Fatalf("expected direct tcp success, got res=%+v err=%v", res, err)
	}
	_ = res.Conn.Close()
}
func TestOrchestrator_HolePunch(t *testing.T) {
	ctx := context.Background()
	o := NATOrchestrator{
		TCPDial:      func(ctx context.Context, addr string) (net.Conn, error) { return nil, errors.New("fail") },
		Rendezvous:   fakeRendezvous{pub: "1.2.3.4:5678"},
		HolePunch:    fakeHolePunch{err: nil},
		DialTimeout:  time.Second,
		PunchTimeout: time.Second,
	}
	res, err := o.Connect(ctx, "self", "peer", "ignored")
	if err != nil || res.Mode != ConnectUDPHole {
		t.Fatalf("expected hole punch success, got res=%+v err=%v", res, err)
	}
}

func TestOrchestrator_RelayFallback(t *testing.T) {
	ctx := context.Background()
	o := NATOrchestrator{
		TCPDial:     func(ctx context.Context, addr string) (net.Conn, error) { return nil, errors.New("fail") },
		Rendezvous:  fakeRendezvous{err: errors.New("fail")},
		HolePunch:   fakeHolePunch{err: errors.New("fail")},
		RelayClient: fakeRelay{},
	}
	res, err := o.Connect(ctx, "self", "peer", "ignored")
	if err != nil || res.Mode != ConnectRelay || res.Relay == nil {
		t.Fatalf("expected relay success, got res=%+v err=%v", res, err)
	}
	_ = res.Relay.Close()
}

func TestOrchestrator_AllFail(t *testing.T) {
	ctx := context.Background()
	o := NATOrchestrator{
		TCPDial:     func(ctx context.Context, addr string) (net.Conn, error) { return nil, errors.New("fail") },
		Rendezvous:  fakeRendezvous{err: errors.New("fail")},
		HolePunch:   fakeHolePunch{err: errors.New("fail")},
		RelayClient: fakeRelay{openErr: errors.New("fail")},
	}
	_, err := o.Connect(ctx, "self", "peer", "ignored")
	if err == nil {
		t.Fatalf("expected error when all strategies fail")
	}
}

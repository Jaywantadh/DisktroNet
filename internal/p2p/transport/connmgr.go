package transport

import (
    "context"
    "net"
    "math/rand"
    "sync"
    "sync/atomic"
    "time"
)

// ConnectionManager manages secure connections and liveness.
type ConnectionManager interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Ensure(ctx context.Context, peerID string, addr string) (net.Conn, error)
	RegisterInbound(ctx context.Context, c net.Conn, peerID string)
	ClosePeer(peerID string) error
	Stats() Stats
}

type Stats struct {
	Peers           int
	LiveConnections int
	Reconnects      uint64
}

type ConnMgrOptions struct {
    MaxConnsPerPeer int
    IdleTimeout     time.Duration
    HeartbeatEvery  time.Duration
    DialTimeout     time.Duration
    BackoffMin      time.Duration
    BackoffMax      time.Duration
    WarmPeers       map[string]bool
    // Injected dialing and handshake
    DialFunc  func(ctx context.Context, addr string) (net.Conn, error)
    Handshake Handshake // optional
    // Optional orchestrator for policy-based escalation (Direct -> UDP -> Relay)
    Orchestrator *NATOrchestrator
    // Optional identity for orchestrator flows
    SelfID string
}

// shard holds a partition of peer connections to reduce lock contention.
type shard struct {
    mu    sync.RWMutex
    peers map[string]*peerConn
}

type ConnManager struct {
	opts   ConnMgrOptions
	ctx    context.Context
	cancel context.CancelFunc

	shards []shard

	reconnects uint64
}

func NewConnManager(opts ConnMgrOptions) *ConnManager {
    if opts.MaxConnsPerPeer <= 0 {
        opts.MaxConnsPerPeer = 2
    }
    cm := &ConnManager{opts: opts, shards: make([]shard, 8)}
    for i := range cm.shards {
        cm.shards[i].peers = make(map[string]*peerConn)
    }
    return cm
}

func (m *ConnManager) Start(ctx context.Context) error {
    m.ctx, m.cancel = context.WithCancel(ctx)
    return nil
}

func (m *ConnManager) Stop(ctx context.Context) error {
    if m.cancel != nil {
        m.cancel()
    }
    // Close all peers
    for i := range m.shards {
        m.shards[i].mu.Lock()
        for _, pc := range m.shards[i].peers {
            pc.close()
        }
        m.shards[i].peers = make(map[string]*peerConn)
        m.shards[i].mu.Unlock()
    }
    return nil
}

func (m *ConnManager) shardFor(peerID string) *shard {
    // simple hash
    var h uint32
    for i := 0; i < len(peerID); i++ {
        h = h*16777619 ^ uint32(peerID[i])
    }
    return &m.shards[int(h)%len(m.shards)]
}

func (m *ConnManager) Ensure(ctx context.Context, peerID string, addr string) (net.Conn, error) {
    sh := m.shardFor(peerID)
    sh.mu.Lock()
    pc := sh.peers[peerID]
    if pc == nil {
        pc = newPeerConn(m, peerID)
        sh.peers[peerID] = pc
    }
    sh.mu.Unlock()
    return pc.ensure(ctx, addr)
}

// RegisterInbound hands off an accepted inbound connection to the manager.
func (m *ConnManager) RegisterInbound(ctx context.Context, c net.Conn, peerID string) {
    sh := m.shardFor(peerID)
    sh.mu.Lock()
    pc := sh.peers[peerID]
    if pc == nil {
        pc = newPeerConn(m, peerID)
        sh.peers[peerID] = pc
    }
    sh.mu.Unlock()
    pc.setConn(c)
}

func (m *ConnManager) ClosePeer(peerID string) error {
    sh := m.shardFor(peerID)
    sh.mu.Lock()
    defer sh.mu.Unlock()
    if pc := sh.peers[peerID]; pc != nil {
        pc.close()
        delete(sh.peers, peerID)
    }
    return nil
}

func (m *ConnManager) Stats() Stats {
    st := Stats{}
    for i := range m.shards {
        m.shards[i].mu.RLock()
        st.Peers += len(m.shards[i].peers)
        for _, pc := range m.shards[i].peers {
            if pc.connLoad() != nil {
                st.LiveConnections++
            }
        }
        m.shards[i].mu.RUnlock()
    }
    st.Reconnects = atomic.LoadUint64(&m.reconnects)
    return st
}

// peerConn manages a single peer connection lifecycle.
type peerConn struct {
    m      *ConnManager
    peerID string

    mu   sync.RWMutex
    conns []net.Conn
    rr    int // round-robin index

    // dialing coordination
    dialCh  chan struct{}
    lastErr error

    ctx    context.Context
    cancel context.CancelFunc
}

func newPeerConn(m *ConnManager, peerID string) *peerConn {
    ctx, cancel := context.WithCancel(m.ctx)
    return &peerConn{m: m, peerID: peerID, ctx: ctx, cancel: cancel}
}

func (p *peerConn) connLoad() net.Conn {
    p.mu.RLock()
    defer p.mu.RUnlock()
    // return any available connection (round-robin)
    if len(p.conns) == 0 {
        return nil
    }
    // advance rr safely
    if p.rr >= len(p.conns) {
        p.rr = 0
    }
    c := p.conns[p.rr]
    p.rr = (p.rr + 1) % len(p.conns)
    return c
}

func (p *peerConn) setConn(c net.Conn) {
    p.mu.Lock()
    // cap pool size
    max := p.m.opts.MaxConnsPerPeer
    if max <= 0 {
        max = 1
    }
    if len(p.conns) >= max {
        // replace oldest (rr points to next to use; close current index for simplicity)
        idx := p.rr % len(p.conns)
        _ = p.conns[idx].Close()
        p.conns[idx] = c
    } else {
        p.conns = append(p.conns, c)
    }
    p.mu.Unlock()
    // Start per-connection goroutine
    go p.run()
}

func (p *peerConn) ensure(ctx context.Context, addr string) (net.Conn, error) {
    if c := p.connLoad(); c != nil {
        return c, nil
    }
    // Serialize dials per peer; deduplicate concurrent Ensure calls
    p.mu.Lock()
    if len(p.conns) > 0 { // double-check with pool under lock
        c := p.conns[0]
        p.mu.Unlock()
        return c, nil
    }
    if p.dialCh == nil {
        // We are the dialer
        p.dialCh = make(chan struct{})
        p.mu.Unlock()
        defer func() {
            p.mu.Lock()
            close(p.dialCh)
            p.dialCh = nil
            p.mu.Unlock()
        }()

        // Backoff loop
        var attempt int
        for {
            // Prepare context with dial timeout per attempt
            dctx := ctx
            if p.m.opts.DialTimeout > 0 {
                var cancel context.CancelFunc
                dctx, cancel = context.WithTimeout(ctx, p.m.opts.DialTimeout)
                defer cancel()
            }
            // metrics: attempt
            Metrics.DialAttempt(p.peerID)
            var c net.Conn
            var err error
            if o := p.m.opts.Orchestrator; o != nil {
                // Use orchestrator escalation policy
                o.DialTimeout = p.m.opts.DialTimeout
                res, cerr := o.Connect(dctx, p.m.opts.SelfID, p.peerID, addr)
                if cerr == nil {
                    switch res.Mode {
                    case ConnectDirectTCP:
                        c = res.Conn
                    case ConnectRelay:
                        if res.Relay != nil { c = NewSessionConn(res.Relay) }
                    case ConnectUDPHole:
                        // No stream abstraction; treat as not connected and continue retries
                        err = context.DeadlineExceeded
                    }
                } else {
                    err = cerr
                }
            } else if p.m.opts.DialFunc != nil {
                // Legacy direct dial path
                raw, derr := p.m.opts.DialFunc(dctx, addr)
                if derr == nil {
                    c = raw
                    if p.m.opts.Handshake != nil {
                        if cc, herr := p.m.opts.Handshake.Client(raw); herr == nil {
                            c = cc
                        } else {
                            _ = raw.Close()
                            err = herr
                        }
                    }
                } else {
                    err = derr
                }
            } else {
                p.mu.Lock(); p.lastErr = ErrNoDialFunc; p.mu.Unlock()
                return nil, ErrNoDialFunc
            }
            if err == nil && c != nil {
                Metrics.DialSuccess("ensure")
                p.setConn(c)
                return c, nil
            }
            // metrics: failure
            Metrics.DialFailure("ensure")
            // failed: store error and backoff
            p.mu.Lock(); p.lastErr = err; p.mu.Unlock()
            // compute backoff with jitter
            min := p.m.opts.BackoffMin
            if min <= 0 { min = 200 * time.Millisecond }
            max := p.m.opts.BackoffMax
            if max <= 0 { max = 5 * time.Second }
            delay := min << attempt
            if delay > max { delay = max }
            // jitter up to 50%
            jitter := time.Duration(rand.Int63n(int64(delay)/2))
            sleep := delay + jitter
            timer := time.NewTimer(sleep)
            select {
            case <-ctx.Done():
                timer.Stop()
                return nil, ctx.Err()
            case <-p.m.ctx.Done():
                timer.Stop()
                return nil, context.Canceled
            case <-timer.C:
                attempt++
                continue
            }
        }
    }
    // Another goroutine is dialing; wait for it
    ch := p.dialCh
    p.mu.Unlock()
    select {
    case <-ch:
        if c := p.connLoad(); c != nil {
            return c, nil
        }
        p.mu.RLock(); err := p.lastErr; p.mu.RUnlock()
        if err != nil { return nil, err }
        return nil, ErrNoDialFunc
    case <-ctx.Done():
        return nil, ctx.Err()
    case <-p.m.ctx.Done():
        return nil, context.Canceled
    }
}

func (p *peerConn) run() {
    hb := p.m.opts.HeartbeatEvery
    if hb <= 0 {
        hb = 30 * time.Second
    }
    ticker := time.NewTicker(hb)
    defer ticker.Stop()
    for {
        select {
        case <-p.ctx.Done():
            return
        case <-ticker.C:
            // Heartbeat via read deadline; avoids protocol coupling for now
            if to := p.m.opts.IdleTimeout; to > 0 {
                p.mu.RLock()
                conns := append([]net.Conn(nil), p.conns...)
                p.mu.RUnlock()
                for _, c := range conns {
                    if c != nil {
                        _ = c.SetReadDeadline(time.Now().Add(to))
                    }
                }
            }
        }
    }
}

func (p *peerConn) close() {
    p.cancel()
    p.mu.Lock()
    for i := range p.conns {
        if p.conns[i] != nil {
            _ = p.conns[i].Close()
        }
    }
    p.conns = nil
    p.mu.Unlock()
}

var ErrNoDialFunc = &net.AddrError{Err: "no dial func", Addr: ""}

package relay

import (
    "bufio"
    "context"
    "encoding/binary"
    "errors"
    "io"
    "net"
    "sync"
    "time"
)

// TCPRelayServer is a simple relay server that pairs clients by destPeer
// and forwards framed messages between them.
type TCPRelayServer struct {
    Addr        string        // e.g. ":0" for ephemeral
    IdleTimeout time.Duration // idle connection timeout
    MaxFrame    uint32        // maximum frame payload length (bytes)

    ln   net.Listener
    mu   sync.Mutex
    wait map[string]*relayWait
}

type relayWait struct {
    ch chan net.Conn
}
func (s *TCPRelayServer) Start() error {
    ln, err := net.Listen("tcp", s.Addr)
    if err != nil {
        return err
    }
    s.ln = ln
    s.mu.Lock()
    if s.wait == nil {
        s.wait = make(map[string]*relayWait)
    }
    s.mu.Unlock()
    go s.acceptLoop()
    return nil
}

// AddrString returns the bound address of the relay server.
func (s *TCPRelayServer) AddrString() string {
    if s.ln == nil { return "" }
    return s.ln.Addr().String()
}

// Close stops the relay server listener.
func (s *TCPRelayServer) Close() error {
    if s.ln != nil { return s.ln.Close() }
    return nil
}

// acceptLoop accepts incoming TCP connections.
func (s *TCPRelayServer) acceptLoop() {
    for {
        c, err := s.ln.Accept()
        if err != nil {
            return
        }
        go s.handleConn(c)
    }
}

// AddrString returns the bound address of the relay server.
func (s *TCPRelayServer) handleConn(c net.Conn) {
    br := bufio.NewReader(c)
    dest, err := readFrame(br, s.maxFrame())
    if err != nil {
        _ = c.Close()
        return
    }
    peer := string(dest)
    // Pair connections by peer key
    s.mu.Lock()
    w, ok := s.wait[peer]
    if !ok {
        // First arriver: create channel and wait for partner
        w = &relayWait{ch: make(chan net.Conn, 1)}
        s.wait[peer] = w
        s.mu.Unlock()
        partner := <-w.ch
        s.mu.Lock(); delete(s.wait, peer); s.mu.Unlock()
        // metrics: a session is established between two peers
        bridgePair(c, partner, s.IdleTimeout, s.maxFrame())
        return
    }
    // Second arriver: send our conn to waiting channel and return; first creates bridges
    s.mu.Unlock()
    w.ch <- c
}

func (s *TCPRelayServer) maxFrame() uint32 {
    if s.MaxFrame == 0 { return 8 << 20 }
    return s.MaxFrame
}

// bridgeConns forwards framed messages from src to dst applying optional idle timeouts.
// bridgePair runs bidirectional forwarding and emits metrics for session lifecycle and bytes.
func bridgePair(a, b net.Conn, idle time.Duration, max uint32) {
    metrics.SessionOpened()
    var once sync.Once
    done := func(){ once.Do(func(){ metrics.SessionClosed() }) }
    go bridgeOne(a, b, idle, max, done)
    go bridgeOne(b, a, idle, max, done)
}

func bridgeOne(src net.Conn, dst net.Conn, idle time.Duration, max uint32, onClose func()) {
    defer func(){ _ = src.Close(); onClose() }()
    bw := bufio.NewWriter(dst)
    br := bufio.NewReader(src)
    for {
        if idle > 0 { _ = src.SetReadDeadline(time.Now().Add(idle)) }
        b, err := readFrame(br, max)
        if err != nil {
            return
        }
        if err := writeFrame(bw, b, max); err != nil { return }
        if err := bw.Flush(); err != nil { return }
        metrics.BytesForwarded(len(b))
    }
}

// TCPRelayClient implements CircuitRelay over TCP framed connection to server.
type TCPRelayClient struct {
    Addr           string        // relay server address
    IdleTimeout    time.Duration
    KeepaliveEvery time.Duration // if >0, send pings when idle
    MaxFrame       uint32        // max frame length (default 8MiB)
}

func (c TCPRelayClient) Open(ctx context.Context, destPeer string) (Session, error) {
    dialer := &net.Dialer{}
    conn, err := dialer.DialContext(ctx, "tcp", c.Addr)
    if err != nil { return nil, err }
    bw := bufio.NewWriter(conn)
    if err := writeFrame(bw, []byte(destPeer), c.maxFrame()); err != nil { conn.Close(); return nil, err }
    if err := bw.Flush(); err != nil { conn.Close(); return nil, err }
    ts := &tcpSession{c: conn, idle: c.IdleTimeout, ka: c.KeepaliveEvery, max: c.maxFrame(), br: bufio.NewReader(conn), bw: bufio.NewWriter(conn)}
    ts.touch()
    ts.startKeepalive()
    return ts, nil
}

type tcpSession struct {
    c    net.Conn
    idle time.Duration
    ka   time.Duration
    max  uint32
    br   *bufio.Reader
    bw   *bufio.Writer
    mu   sync.Mutex
    cls  bool
    last time.Time
}

func (s *tcpSession) Send(p []byte) error {
    s.mu.Lock(); closed := s.cls; s.mu.Unlock(); if closed { return errors.New("session closed") }
    if s.max == 0 { s.max = 8 << 20 }
    if uint32(len(p)+1) > s.max { return io.ErrShortWrite }
    // opcode 0x01 = data
    frame := append([]byte{0x01}, p...)
    if err := writeFrame(s.bw, frame, s.max); err != nil { return err }
    return s.bw.Flush()
}

func (s *tcpSession) Recv() ([]byte, error) {
    if s.idle > 0 { _ = s.c.SetReadDeadline(time.Now().Add(s.idle)) }
    for {
        b, err := readFrame(s.br, s.maxFrame())
        if ne, ok := err.(net.Error); ok && ne.Timeout() { return nil, err }
        if err != nil { return nil, err }
        s.touch()
        if len(b) == 0 { continue }
        switch b[0] {
        case 0x01: // data
            return b[1:], nil
        case 0x02: // ping -> reply pong
            _ = s.sendControl(0x03)
        case 0x03: // pong -> ignore
            continue
        case 0x04: // close
            return nil, io.EOF
        default:
            // unknown control; ignore
            continue
        }
    }
}

func (s *tcpSession) Close() error {
    s.mu.Lock(); s.cls = true; s.mu.Unlock()
    _ = s.sendControl(0x04) // best-effort close opcode
    return s.c.Close()
}

func (s *tcpSession) maxFrame() uint32 {
    if s.max == 0 { return 8 << 20 }
    return s.max
}

func (s *tcpSession) touch() { s.mu.Lock(); s.last = time.Now(); s.mu.Unlock() }

func (s *tcpSession) sendControl(op byte) error {
    s.mu.Lock(); closed := s.cls; s.mu.Unlock(); if closed { return errors.New("session closed") }
    frame := []byte{op}
    if err := writeFrame(s.bw, frame, s.maxFrame()); err != nil { return err }
    return s.bw.Flush()
}

func (s *tcpSession) startKeepalive() {
    if s.ka <= 0 { return }
    t := time.NewTicker(s.ka)
    go func(){
        defer t.Stop()
        for range t.C {
            s.mu.Lock(); closed := s.cls; last := s.last; s.mu.Unlock()
            if closed { return }
            if time.Since(last) >= s.ka {
                _ = s.sendControl(0x02) // ping
            }
        }
    }()
}

// framing: length-prefixed uint32 big endian + payload
func readFrame(r *bufio.Reader, max uint32) ([]byte, error) {
    var n uint32
    if err := binary.Read(r, binary.BigEndian, &n); err != nil { return nil, err }
    if max == 0 { max = 8 << 20 }
    if n > max { return nil, io.ErrUnexpectedEOF }
    buf := make([]byte, n)
    if _, err := io.ReadFull(r, buf); err != nil { return nil, err }
    return buf, nil
}

func writeFrame(w *bufio.Writer, b []byte, max uint32) error {
    if max == 0 { max = 8 << 20 }
    if uint32(len(b)) > max { return io.ErrShortWrite }
    if err := binary.Write(w, binary.BigEndian, uint32(len(b))); err != nil { return err }
    _, err := w.Write(b)
    return err
}

func (c TCPRelayClient) maxFrame() uint32 {
    if c.MaxFrame == 0 { return 8 << 20 }
    return c.MaxFrame
}

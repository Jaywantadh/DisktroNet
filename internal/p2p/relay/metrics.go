package relay

// Metrics provides hooks for relay server/client observability.
// Assign your implementation via SetMetrics(). Default is no-op.
type Metrics interface {
	SessionOpened()
	SessionClosed()
	BytesForwarded(n int)
}

type noop struct{}

func (noop) SessionOpened()         {}
func (noop) SessionClosed()         {}
func (noop) BytesForwarded(int)     {}

var metrics Metrics = noop{}

func SetMetrics(m Metrics) { if m != nil { metrics = m } }

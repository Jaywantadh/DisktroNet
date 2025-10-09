package transport

// TransportMetrics defines hooks for recording key transport events.
// Provide your own implementation and set via SetMetrics(). A no-op
// default is installed by default.
type TransportMetrics interface {
	// Dials
	DialAttempt(peerID string)
	DialSuccess(mode string)
	DialFailure(mode string)

	// STUN
	STUNQuery()
	STUNResult()

	// UDP Hole Punching
	PunchAttempt()
	PunchSuccess()
	PunchFailure()

	// Relay
	RelayOpenSuccess()
	RelayOpenFailure()
}

type noopMetrics struct{}

func (noopMetrics) DialAttempt(string)          {}
func (noopMetrics) DialSuccess(string)          {}
func (noopMetrics) DialFailure(string)          {}
func (noopMetrics) STUNQuery()                  {}
func (noopMetrics) STUNResult()                 {}
func (noopMetrics) PunchAttempt()               {}
func (noopMetrics) PunchSuccess()               {}
func (noopMetrics) PunchFailure()               {}
func (noopMetrics) RelayOpenSuccess()           {}
func (noopMetrics) RelayOpenFailure()           {}

// Metrics is the global metrics sink for the transport package.
var Metrics TransportMetrics = noopMetrics{}

// SetMetrics installs a custom metrics implementation.
func SetMetrics(m TransportMetrics) { if m != nil { Metrics = m } }

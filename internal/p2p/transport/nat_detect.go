package transport

import (
	"context"
	"net"
	"time"

	"github.com/pion/stun"
)

// NATType is a coarse classification for NAT behavior relevant to punching.
type NATType int

const (
	NATUnknown NATType = iota
	NATConeLike   // full/restricted/port-restricted cone (stable mapping across servers)
	NATSymmetric  // symmetric (mapping changes per destination)
)

// NATDetector probes multiple STUN servers to infer whether the NAT is symmetric.
// Heuristic: if the mapped (IP,port) differs across STUN servers, assume symmetric NAT.
type NATDetector struct {
	Servers  []string      // e.g. ["stun.l.google.com:19302", "stun1.l.google.com:19302"]
	Attempts int           // attempts per server
	Timeout  time.Duration // per attempt timeout
}

// Detect queries all configured STUN servers and returns a coarse NATType.
func (d NATDetector) Detect(ctx context.Context) (NATType, map[string]*net.UDPAddr, error) {
	results := make(map[string]*net.UDPAddr)
	if len(d.Servers) == 0 {
		return NATUnknown, results, nil
	}
	attempts := d.Attempts
	if attempts <= 0 { attempts = 1 }

	for _, srv := range d.Servers {
		var mapped *net.UDPAddr
		var lastErr error
		for i := 0; i < attempts; i++ {
			pctx := ctx
			if d.Timeout > 0 {
				var cancel context.CancelFunc
				pctx, cancel = context.WithTimeout(ctx, d.Timeout)
				defer cancel()
			}
			addr, err := d.queryOnce(pctx, srv)
			if err == nil {
				mapped = addr
				break
			}
			lastErr = err
		}
		if mapped != nil {
			results[srv] = mapped
		} else if lastErr != nil {
			// ignore failure; keep going with other servers
			_ = lastErr
		}
	}
	if len(results) == 0 {
		return NATUnknown, results, nil
	}
	// Compare mapped addresses across servers
	var first *net.UDPAddr
	for _, a := range results {
		first = a
		break
	}
	for _, a := range results {
		if !a.IP.Equal(first.IP) || a.Port != first.Port {
			return NATSymmetric, results, nil
		}
	}
	return NATConeLike, results, nil
}

func (d NATDetector) queryOnce(ctx context.Context, server string) (*net.UDPAddr, error) {
	dialer := &net.Dialer{}
	c, err := dialer.DialContext(ctx, "udp", server)
	if err != nil { return nil, err }
	defer c.Close()
	client, err := stun.NewClient(c)
	if err != nil { return nil, err }
	defer client.Close()
	var out *net.UDPAddr
	err = client.Do(stun.MustBuild(stun.TransactionID, stun.BindingRequest), func(res stun.Event) {
		if res.Error != nil { return }
		var xorAddr stun.XORMappedAddress
		if err := xorAddr.GetFrom(res.Message); err == nil {
			out = &net.UDPAddr{IP: xorAddr.IP, Port: xorAddr.Port}
		}
	})
	if err != nil { return nil, err }
	return out, nil
}

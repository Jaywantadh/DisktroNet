package transport

import (
	"context"
	"net"

	"github.com/pion/stun"
)

// STUNClient fetches the external IP via STUN.
type STUNClient struct {
	ServerAddr string // e.g., "stun.l.google.com:19302"
}

func (c STUNClient) ExternalIP(ctx context.Context) (net.IP, error) {
	d := &net.Dialer{}
	conn, err := d.DialContext(ctx, "udp", c.ServerAddr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	client, err := stun.NewClient(conn)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	var ip net.IP
	if err := client.Do(stun.MustBuild(stun.TransactionID, stun.BindingRequest), func(res stun.Event) {
		if res.Error != nil {
			return
		}
		var xorAddr stun.XORMappedAddress
		if err := xorAddr.GetFrom(res.Message); err == nil {
			ip = xorAddr.IP
		}
	}); err != nil {
		return nil, err
	}
	return ip, nil
}

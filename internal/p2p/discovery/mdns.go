package discovery

import (
    "context"
    "fmt"
    "time"
    "strconv"
    "strings"

    zeroconf "github.com/grandcat/zeroconf"
)

// MDNSServiceName is the service record name used on LAN.
const MDNSServiceName = "_disktronet._tcp"

// TXT helpers

// EncodeTXT constructs TXT records containing peer metadata.
// Keys used: peerid, nodetype, port (stringified).
func EncodeTXT(peerID, nodeType string, port int) []string {
    out := []string{}
    if peerID != "" {
        out = append(out, "peerid="+peerID)
    }
    if nodeType != "" {
        out = append(out, "nodetype="+nodeType)
    }
    if port > 0 {
        out = append(out, "port="+strconv.Itoa(port))
    }
    return out
}

// ParseTXT extracts key=value entries into a map.
func ParseTXT(txt []string) map[string]string {
    m := make(map[string]string, len(txt))
    for _, t := range txt {
        if kv := strings.SplitN(t, "=", 2); len(kv) == 2 {
            m[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.TrimSpace(kv[1])
        }
    }
    return m
}

// MDNSBrowser discovers peers on the local network via mDNS.
type MDNSBrowser interface {
	Browse(ctx context.Context, timeout time.Duration) ([]ServiceEntry, error)
}

// ServiceEntry is a small, library-agnostic representation of a discovered service.
type ServiceEntry struct {
	Host string
	Port int
	Text []string
}

// ZeroconfAdvertiser is a concrete mDNS advertiser using grandcat/zeroconf.
type ZeroconfAdvertiser struct {
    server *zeroconf.Server
    name   string
    port   int
    txt    []string
}

func NewZeroconfAdvertiser(name string, port int) *ZeroconfAdvertiser {
    return &ZeroconfAdvertiser{name: name, port: port}
}

// NewZeroconfAdvertiserWithTXT allows specifying custom TXT records.
func NewZeroconfAdvertiserWithTXT(name string, port int, txt []string) *ZeroconfAdvertiser {
    return &ZeroconfAdvertiser{name: name, port: port, txt: txt}
}

func (z *ZeroconfAdvertiser) Start(ctx context.Context) error {
    records := []string{"v=1"}
    if len(z.txt) > 0 {
        records = append(records, z.txt...)
    }
    server, err := zeroconf.Register(z.name, MDNSServiceName, "local.", z.port, records, nil)
    if err != nil {
        return fmt.Errorf("mdns register: %w", err)
    }
    z.server = server
    return nil
}

func (z *ZeroconfAdvertiser) Stop() error {
	if z.server != nil {
		z.server.Shutdown()
	}
	return nil
}

// ZeroconfBrowser is a concrete mDNS browser.
type ZeroconfBrowser struct{}

func (ZeroconfBrowser) Browse(ctx context.Context, timeout time.Duration) ([]ServiceEntry, error) {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		return nil, fmt.Errorf("mdns resolver: %w", err)
	}
	entries := make(chan *zeroconf.ServiceEntry)
	found := make([]ServiceEntry, 0)
	go func() {
		for e := range entries {
			found = append(found, ServiceEntry{Host: e.HostName, Port: e.Port, Text: e.Text})
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := resolver.Browse(ctx, MDNSServiceName, "local.", entries); err != nil {
		return nil, fmt.Errorf("mdns browse: %w", err)
	}
	<-ctx.Done()
	return found, nil
}

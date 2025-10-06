package transport

import (
	"net"
)

// UDPTransport provides simple UDP send/recv primitives.
type UDPTransport struct{}

func (UDPTransport) Listen(addr string) (*net.UDPConn, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	return net.ListenUDP("udp", udpAddr)
}

func (UDPTransport) Dial(addr string) (*net.UDPConn, *net.UDPAddr, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, nil, err
	}
	conn, err := net.DialUDP("udp", nil, udpAddr)
	return conn, udpAddr, err
}

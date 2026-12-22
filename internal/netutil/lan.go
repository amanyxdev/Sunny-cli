// Package netutil selects an IPv4 address reachable by a local phone.
package netutil

import (
	"fmt"
	"net"
	"strings"
)

func LANIP() (net.IP, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	// A UDP connection lets the routing table choose a source without sending packets.
	var preferred net.IP
	if conn, err := net.Dial("udp4", "192.0.2.1:80"); err == nil {
		preferred = conn.LocalAddr().(*net.UDPAddr).IP
		conn.Close()
	}
	var fallback net.IP
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagPointToPoint != 0 || virtual(iface.Name) {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addresses {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip.To4() == nil || !ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast() {
				continue
			}
			if ip.Equal(preferred) {
				return ip, nil
			}
			if fallback == nil || (ip.IsPrivate() && !fallback.IsPrivate()) {
				fallback = ip
			}
		}
	}
	if fallback == nil {
		return nil, fmt.Errorf("no usable LAN IPv4 address found; connect to Wi-Fi or Ethernet")
	}
	return fallback, nil
}

func virtual(name string) bool {
	for _, prefix := range []string{"docker", "br-", "veth", "virbr", "cni", "podman", "tun", "tap", "utun", "wg", "tailscale", "awdl", "llw", "bridge"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

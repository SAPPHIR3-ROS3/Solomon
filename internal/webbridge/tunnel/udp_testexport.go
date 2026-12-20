package tunnel

import "net"

// UseLoopbackUDPRelayForTest binds UDP relay sessions to loopback. Tests only
// reach loopback peers, and a wildcard socket in a freshly built test
// executable makes Windows Firewall prompt for administrator approval.
func UseLoopbackUDPRelayForTest() {
	udpRelayAddr = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
}

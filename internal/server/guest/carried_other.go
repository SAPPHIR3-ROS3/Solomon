//go:build !linux && !darwin && !windows

package guest

import "net/netip"

func carried(_, _ netip.AddrPort) bool { return false }

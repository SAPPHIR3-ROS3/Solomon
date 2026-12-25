package portrelay

import "net/netip"

func SetLANAddressesForTest(list func([]netip.Addr) []netip.Addr) func() {
	previous := lanAddresses
	lanAddresses = func() ([]netip.Addr, error) {
		addresses, err := previous()
		return list(addresses), err
	}
	return func() { lanAddresses = previous }
}

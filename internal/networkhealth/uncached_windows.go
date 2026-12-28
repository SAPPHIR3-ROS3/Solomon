package networkhealth

import (
	"context"
	"errors"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

const queryBypassCache = 0x8

func uncachedLookup(ctx context.Context, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	type result struct {
		addresses []netip.Addr
		err       error
	}
	done := make(chan result, 1)
	go func() {
		ipv4, err4 := queryUncached(host, windows.DNS_TYPE_A)
		ipv6, err6 := queryUncached(host, windows.DNS_TYPE_AAAA)
		addresses := append(ipv4, ipv6...)
		if len(addresses) > 0 {
			done <- result{addresses: addresses}
			return
		}
		done <- result{err: errors.Join(err4, err6, errors.New("no address"))}
	}()
	select {
	case found := <-done:
		return found.addresses, found.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func queryUncached(host string, kind uint16) ([]netip.Addr, error) {
	var records *windows.DNSRecord
	if err := windows.DnsQuery(host, kind, queryBypassCache, nil, &records, nil); err != nil {
		return nil, err
	}
	defer windows.DnsRecordListFree(records, 1)
	var addresses []netip.Addr
	for record := records; record != nil; record = record.Next {
		if record.Type != kind {
			continue
		}
		if kind == windows.DNS_TYPE_A {
			addresses = append(addresses, netip.AddrFrom4(*(*[4]byte)(unsafe.Pointer(&record.Data[0]))))
		} else {
			addresses = append(addresses, netip.AddrFrom16(*(*[16]byte)(unsafe.Pointer(&record.Data[0]))))
		}
	}
	return addresses, nil
}

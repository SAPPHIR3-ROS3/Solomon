package networkhealth

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

type Cause string

const (
	Offline      Cause = "offline"
	Proxy        Cause = "proxy"
	Interrupted  Cause = "interrupted"
	HostsFile    Cause = "hosts_file"
	Blocked      Cause = "dns_blocked"
	ResolverDown Cause = "dns_server_down"
	Unreachable  Cause = "unreachable"
)

type Diagnosis struct {
	Host     string
	Cause    Cause
	Online   bool
	Repaired bool
	Steps    []string
}

var controlHosts = []string{"example.com", "github.com", "www.wikipedia.org"}

func (d Diagnosis) Found() bool { return d.Cause != "" }

func (d Diagnosis) NeedsReport() bool { return d.Found() && d.Online && !d.Repaired }

func (d Diagnosis) Summary() string {
	if d.Repaired {
		if d.Cause == ResolverDown {
			return fmt.Sprintf("Connection to %s repaired: the DNS server of this computer does not answer, so Solomon is using a public one for this address.", d.Host)
		}
		return fmt.Sprintf("The connection to %s was interrupted and now works again.", d.Host)
	}
	switch d.Cause {
	case Offline:
		return "This computer is not connected to the internet. Check the connection and try again."
	case Proxy:
		return fmt.Sprintf("Solomon cannot reach %s through the configured proxy. Check the HTTPS_PROXY and HTTP_PROXY settings.", d.Host)
	case HostsFile:
		return fmt.Sprintf("The hosts file of this computer contains an entry for %s that prevents the connection.", d.Host)
	case Blocked:
		return fmt.Sprintf("The internet works, but %s cannot be found. A DNS filter, a VPN or an antivirus may be blocking it.", d.Host)
	case ResolverDown:
		return fmt.Sprintf("The internet works, but the DNS server of this computer does not answer, so %s cannot be found.", d.Host)
	case Unreachable:
		return fmt.Sprintf("The internet works, but %s does not accept the connection. A firewall, a VPN or an antivirus may be blocking it, or the service is down.", d.Host)
	}
	return ""
}

func (c Checks) Diagnose(ctx context.Context, failure error, hostKey string, repair bool) Diagnosis {
	found, ok := failureTarget(failure, hostKey)
	if !ok {
		return Diagnosis{}
	}
	d := Diagnosis{Host: found.host}
	d.Online = c.Online(ctx)
	d.step("internet", d.Online)
	switch {
	case c.UsesProxy(found.address):
		d.Cause = Proxy
	case !d.Online:
		d.Cause = Offline
	default:
		c.inspect(ctx, found, &d, repair)
	}
	if ctx.Err() != nil {
		return Diagnosis{}
	}
	return d
}

func (d *Diagnosis) step(name string, result any) {
	d.Steps = append(d.Steps, fmt.Sprintf("%s=%v", name, result))
}

func (c Checks) inspect(ctx context.Context, found target, d *Diagnosis, repair bool) {
	c.Unpin(found.host)
	if repair {
		d.step("dns_cache_cleared", c.FlushCache(ctx) == nil)
	}
	resolved := c.resolves(ctx, found.host)
	d.step("host_resolves", resolved)
	if resolved && repair {
		connects := c.Connect(ctx, found.host, found.port) == nil
		d.step("host_connects", connects)
		if connects {
			d.Cause, d.Repaired = Interrupted, true
			return
		}
	}
	if c.InHostsFile(found.host) {
		d.Cause = HostsFile
		return
	}
	if repair && c.pin(ctx, found, d, "uncached_dns", c.UncachedLookup) {
		d.Cause, d.Repaired = Interrupted, true
		return
	}
	if resolved {
		d.Cause = Unreachable
		return
	}
	others := slices.ContainsFunc(controlHosts, func(host string) bool { return c.resolves(ctx, host) })
	d.step("other_hosts_resolve", others)
	if others {
		d.Cause = Blocked
		return
	}
	d.Cause = ResolverDown
	d.Repaired = repair && knownPublicHost(found.host) && c.pin(ctx, found, d, "public_dns", c.PublicLookup)
}

func (c Checks) pin(ctx context.Context, found target, d *Diagnosis, name string, lookup func(context.Context, string) ([]netip.Addr, error)) bool {
	if found.sidecar {
		d.step(name, "not_applicable_to_sidecar")
		return false
	}
	addresses, err := lookup(ctx, found.host)
	addresses = slices.DeleteFunc(addresses, func(address netip.Addr) bool { return !reachable(address) })
	works := false
	if err == nil && len(addresses) > 0 {
		c.Pin(found.host, addresses)
		works = c.Connect(ctx, found.host, found.port) == nil
		if !works {
			c.Unpin(found.host)
		}
	}
	d.step(name+"_works", works)
	return works
}

func (c Checks) resolves(ctx context.Context, host string) bool {
	addresses, err := c.Lookup(ctx, host)
	return err == nil && slices.ContainsFunc(addresses, func(address netip.Addr) bool { return reachable(address) })
}

type Error struct {
	Err       error
	Diagnosis Diagnosis
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Hint() string {
	hint := e.Diagnosis.Summary()
	if e.Diagnosis.NeedsReport() {
		hint += " To send a report from a terminal, run: solomon support"
	}
	return hint
}

func (e *Error) DiagnosticFields() map[string]any {
	return map[string]any{
		"network_cause":  string(e.Diagnosis.Cause),
		"network_checks": strings.Join(e.Diagnosis.Steps, " "),
	}
}

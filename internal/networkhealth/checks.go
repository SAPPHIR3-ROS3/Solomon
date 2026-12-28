package networkhealth

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

const (
	checkTimeout = 3 * time.Second
	pinLifetime  = 10 * time.Minute
)

type Checks struct {
	UsesProxy      func(*url.URL) bool
	Online         func(context.Context) bool
	Lookup         func(context.Context, string) ([]netip.Addr, error)
	UncachedLookup func(context.Context, string) ([]netip.Addr, error)
	PublicLookup   func(context.Context, string) ([]netip.Addr, error)
	FlushCache     func(context.Context) error
	InHostsFile    func(string) bool
	Connect        func(ctx context.Context, host, port string) error
	Pin            func(string, []netip.Addr)
	Unpin          func(string)
}

func SystemChecks() Checks {
	return Checks{
		UsesProxy:      usesProxy,
		Online:         online,
		Lookup:         lookup,
		UncachedLookup: uncachedLookup,
		PublicLookup:   publicLookup,
		FlushCache:     flushCache,
		InHostsFile:    inHostsFile,
		Connect:        connect,
		Pin: func(host string, addresses []netip.Addr) {
			networkpolicy.PinAddresses(host, addresses, pinLifetime)
		},
		Unpin: networkpolicy.UnpinAddresses,
	}
}

func usesProxy(address *url.URL) bool {
	proxy, err := http.ProxyFromEnvironment(&http.Request{URL: address})
	return err == nil && proxy != nil
}

var internetAddresses = []string{"1.1.1.1", "8.8.8.8", "9.9.9.9", "2606:4700:4700::1111"}

func online(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	results := make(chan bool, len(internetAddresses))
	for _, address := range internetAddresses {
		go func() {
			conn, err := networkpolicy.DialContext(ctx, "tcp", net.JoinHostPort(address, "443"))
			if err != nil {
				results <- false
				return
			}
			defer conn.Close()
			results <- tls.Client(conn, &tls.Config{ServerName: address}).HandshakeContext(ctx) == nil
		}()
	}
	for range internetAddresses {
		if <-results {
			return true
		}
	}
	return false
}

func lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

func connect(ctx context.Context, host, port string) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	conn, err := networkpolicy.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return err
	}
	return conn.Close()
}

func publicLookup(ctx context.Context, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{DialContext: networkpolicy.DialContext, DisableKeepAlives: true}}
	var failures []error
	for _, server := range []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/resolve"} {
		for _, kind := range []string{"A", "AAAA"} {
			addresses, err := queryPublic(ctx, client, server+"?name="+host+"&type="+kind)
			if err != nil {
				failures = append(failures, err)
				break
			}
			if len(addresses) > 0 {
				return addresses, nil
			}
		}
	}
	return nil, errors.Join(append(failures, fmt.Errorf("public DNS has no address for %s", host))...)
}

func queryPublic(ctx context.Context, client *http.Client, address string) ([]netip.Addr, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/dns-json")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("public DNS: %s", response.Status)
	}
	var answer struct {
		Answer []struct {
			Data string `json:"data"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&answer); err != nil {
		return nil, err
	}
	var addresses []netip.Addr
	for _, record := range answer.Answer {
		if parsed, err := netip.ParseAddr(record.Data); err == nil && reachable(parsed) {
			addresses = append(addresses, parsed.Unmap())
		}
	}
	return addresses, nil
}

func reachable(address netip.Addr) bool {
	address = address.Unmap()
	return address.IsGlobalUnicast() && !address.IsPrivate()
}

func flushCache(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	command := []string{"resolvectl", "--no-ask-password", "flush-caches"}
	switch runtime.GOOS {
	case "windows":
		command = []string{filepath.Join(os.Getenv("SystemRoot"), "System32", "ipconfig.exe"), "/flushdns"}
	case "darwin":
		command = []string{"/usr/bin/dscacheutil", "-flushcache"}
	}
	return childproc.CommandContext(ctx, command[0], command[1:]...).Run()
}

func hostsFile() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	}
	return "/etc/hosts"
}

func inHostsFile(host string) bool {
	file, err := os.Open(hostsFile())
	if err != nil {
		return false
	}
	defer file.Close()
	return HostsFileNames(file, host)
}

func HostsFileNames(content io.Reader, host string) bool {
	scanner := bufio.NewScanner(content)
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) > 1 && slices.ContainsFunc(fields[1:], func(name string) bool { return strings.EqualFold(name, host) }) {
			return true
		}
	}
	return false
}

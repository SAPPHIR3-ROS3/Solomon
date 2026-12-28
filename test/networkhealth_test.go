package test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhealth"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

func lookupFailure(host string) error {
	return &url.Error{Op: "Post", URL: "https://" + host + "/v1/responses", Err: &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}}}
}

func dialFailure(host string) error {
	return &url.Error{Op: "Post", URL: "https://" + host + "/v1/responses", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}
}

type fakeNetwork struct {
	offline     bool
	proxy       bool
	flushes     int
	resolves    map[string]string
	flushed     map[string]string
	hosts       bool
	refuses     bool
	unreachable bool
	pinned      []netip.Addr
	uncached    string
	public      int
}

func (f *fakeNetwork) checks() networkhealth.Checks {
	return networkhealth.Checks{
		UsesProxy: func(*url.URL) bool { return f.proxy },
		Online:    func(context.Context) bool { return !f.offline },
		Lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			if address, ok := f.resolves[host]; ok {
				return []netip.Addr{netip.MustParseAddr(address)}, nil
			}
			return nil, errors.New("no such host")
		},
		UncachedLookup: func(context.Context, string) ([]netip.Addr, error) {
			if f.uncached == "" {
				return nil, errors.New("no such host")
			}
			return []netip.Addr{netip.MustParseAddr(f.uncached)}, nil
		},
		PublicLookup: func(context.Context, string) ([]netip.Addr, error) {
			f.public++
			return []netip.Addr{netip.MustParseAddr("104.18.32.47")}, nil
		},
		FlushCache: func(context.Context) error {
			f.flushes++
			if f.flushed != nil {
				f.resolves = f.flushed
			}
			return nil
		},
		InHostsFile: func(string) bool { return f.hosts },
		Connect: func(context.Context, string, string) error {
			if f.refuses && len(f.pinned) == 0 || f.unreachable {
				return errors.New("refused")
			}
			return nil
		},
		Pin:   func(_ string, addresses []netip.Addr) { f.pinned = addresses },
		Unpin: func(string) { f.pinned = nil },
	}
}

func TestNetworkDiagnosis(t *testing.T) {
	working := map[string]string{"chatgpt.com": "104.18.32.47", "example.com": "104.20.1.1"}
	others := map[string]string{"example.com": "104.20.1.1"}
	for _, tc := range []struct {
		name     string
		network  fakeNetwork
		failure  error
		cause    networkhealth.Cause
		repaired bool
		report   bool
		public   int
	}{
		{"offline", fakeNetwork{offline: true}, lookupFailure("chatgpt.com"), networkhealth.Offline, false, false, 0},
		{"stale cache", fakeNetwork{flushed: working}, lookupFailure("chatgpt.com"), networkhealth.Interrupted, true, false, 0},
		{"stale cache that cannot be cleared", fakeNetwork{resolves: others, uncached: "104.18.32.47"}, lookupFailure("chatgpt.com"), networkhealth.Interrupted, true, false, 0},
		{"stale address", fakeNetwork{resolves: working, refuses: true, uncached: "104.18.32.48"}, dialFailure("chatgpt.com"), networkhealth.Interrupted, true, false, 0},
		{"blocked by a local answer", fakeNetwork{resolves: others, uncached: "0.0.0.0"}, lookupFailure("chatgpt.com"), networkhealth.Blocked, false, true, 0},
		{"unreachable after a public lookup", fakeNetwork{unreachable: true}, lookupFailure("chatgpt.com"), networkhealth.ResolverDown, false, true, 1},
		{"hosts file", fakeNetwork{resolves: others, hosts: true, uncached: "104.18.32.47"}, lookupFailure("chatgpt.com"), networkhealth.HostsFile, false, true, 0},
		{"blocked name", fakeNetwork{resolves: others}, lookupFailure("chatgpt.com"), networkhealth.Blocked, false, true, 0},
		{"name redirected to this computer", fakeNetwork{resolves: map[string]string{"chatgpt.com": "0.0.0.0", "example.com": "104.20.1.1"}}, dialFailure("chatgpt.com"), networkhealth.Blocked, false, true, 0},
		{"dns server down", fakeNetwork{}, lookupFailure("chatgpt.com"), networkhealth.ResolverDown, true, false, 1},
		{"dns server down for a private name", fakeNetwork{}, lookupFailure("llm.company.example"), networkhealth.ResolverDown, false, true, 0},
		{"connection refused", fakeNetwork{resolves: working, refuses: true}, dialFailure("chatgpt.com"), networkhealth.Unreachable, false, true, 0},
		{"sidecar", fakeNetwork{resolves: others}, errors.New("502 getaddrinfo ENOTFOUND api.anthropic.com"), networkhealth.Blocked, false, true, 0},
		{"sidecar without a dns server", fakeNetwork{uncached: "104.18.32.47"}, errors.New("502 Claude connection error: cannot reach api.anthropic.com"), networkhealth.ResolverDown, false, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.network.checks().Diagnose(context.Background(), tc.failure, "chatgpt.com", true)
			if got.Cause != tc.cause || got.Repaired != tc.repaired || got.NeedsReport() != tc.report || tc.network.public != tc.public {
				t.Fatalf("diagnosis %+v, report %t, public lookups %d", got, got.NeedsReport(), tc.network.public)
			}
			if (len(tc.network.pinned) > 0) != (tc.repaired && (tc.cause == networkhealth.ResolverDown || tc.network.uncached != "")) {
				t.Fatalf("pinned %v", tc.network.pinned)
			}
			if got.Summary() == "" {
				t.Fatal("no explanation")
			}
		})
	}
}

func TestNetworkDiagnosisIgnoresOtherFailures(t *testing.T) {
	network := fakeNetwork{}
	for _, failure := range []error{
		nil, errors.New("401 Unauthorized"), context.Canceled,
		dialFailure("localhost:1234"), dialFailure("127.0.0.1:1234"), lookupFailure("studio.local"), lookupFailure("server.tail1234.ts.net"),
	} {
		if got := network.checks().Diagnose(context.Background(), failure, "chatgpt.com", true); got.Found() {
			t.Errorf("%v diagnosed as %+v", failure, got)
		}
	}
}

func TestNetworkDiagnosisReportsProxy(t *testing.T) {
	network := fakeNetwork{proxy: true}
	got := network.checks().Diagnose(context.Background(), lookupFailure("chatgpt.com"), "", true)
	if got.Cause != networkhealth.Proxy || got.Repaired || network.flushes != 0 {
		t.Fatalf("diagnosis %+v, flushes %d", got, network.flushes)
	}
}

func recoveringBackend(recovery *networkhealth.Recovery, complete func() error) *llm.ResilientBackend {
	backend := llm.NewResilientBackend(retryNetworkBackend{complete: complete}, "chatgpt.com", config.APIResiliencePolicy{MaxRetries: 2}, llm.NewCircuitRegistry())
	backend.Recover = recovery.Recover
	return backend
}

func problems(t *testing.T) (reports, notices int) {
	t.Helper()
	entries, err := logging.ReadNotifications()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		switch {
		case entry.Action == logging.NotificationReport:
			reports++
		case entry.Level == "system":
			notices++
		}
	}
	return reports, notices
}

func TestRepairedNetworkRetriesTheTurn(t *testing.T) {
	defer logging.IsolateNotificationsForTest(t.TempDir())()
	network := fakeNetwork{}
	attempts := 0
	backend := recoveringBackend(&networkhealth.Recovery{Checks: network.checks()}, func() error {
		attempts++
		if len(network.pinned) == 0 {
			return lookupFailure("chatgpt.com")
		}
		return nil
	})
	if _, err := backend.CompleteText(context.Background(), llm.SimpleCompletionRequest{}); err != nil || attempts != 3 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
	if reports, notices := problems(t); reports != 0 || notices != 1 {
		t.Fatalf("reports %d, notices %d", reports, notices)
	}
}

func TestUnrepairedNetworkAsksForAReportOnce(t *testing.T) {
	defer logging.IsolateNotificationsForTest(t.TempDir())()
	network := fakeNetwork{resolves: map[string]string{"example.com": "104.20.1.1"}}
	attempts := 0
	backend := recoveringBackend(&networkhealth.Recovery{Checks: network.checks()}, func() error { attempts++; return lookupFailure("chatgpt.com") })
	var err error
	for range 2 {
		_, err = backend.CompleteText(context.Background(), llm.SimpleCompletionRequest{})
	}
	if attempts != 4 {
		t.Fatalf("attempts %d", attempts)
	}
	if reports, _ := problems(t); reports != 1 {
		t.Fatalf("reports %d", reports)
	}
	shown := llm.UserFacingAPIError(err)
	if !strings.Contains(shown, "no such host") || strings.Count(shown, "hint:") != 1 || !strings.Contains(shown, "DNS filter") {
		t.Fatalf("shown error:\n%s", shown)
	}
}

func TestFailedRepairAsksForAReport(t *testing.T) {
	defer logging.IsolateNotificationsForTest(t.TempDir())()
	network := fakeNetwork{resolves: map[string]string{"chatgpt.com": "104.18.32.47"}}
	attempts := 0
	backend := recoveringBackend(&networkhealth.Recovery{Checks: network.checks()}, func() error { attempts++; return dialFailure("chatgpt.com") })
	_, err := backend.CompleteText(context.Background(), llm.SimpleCompletionRequest{})
	if err == nil || attempts != 3 {
		t.Fatalf("attempts %d, error %v", attempts, err)
	}
	if reports, _ := problems(t); reports != 1 {
		t.Fatalf("reports %d", reports)
	}
}

func TestOfflineComputerDoesNotAskForAReport(t *testing.T) {
	defer logging.IsolateNotificationsForTest(t.TempDir())()
	network := fakeNetwork{offline: true}
	backend := recoveringBackend(&networkhealth.Recovery{Checks: network.checks()}, func() error { return lookupFailure("chatgpt.com") })
	_, err := backend.CompleteText(context.Background(), llm.SimpleCompletionRequest{})
	if reports, _ := problems(t); reports != 0 || !strings.Contains(llm.UserFacingAPIError(err), "not connected to the internet") {
		t.Fatalf("reports %d, error %v", reports, llm.UserFacingAPIError(err))
	}
}

func TestPinnedAddressesReplaceTheLookup(t *testing.T) {
	const host = "pinned.invalid"
	networkpolicy.PinAddresses(host, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, time.Minute)
	defer networkpolicy.UnpinAddresses(host)
	var dialed []string
	dial := networkpolicy.WrapDial(func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if len(dialed) == 1 {
			client, server := net.Pipe()
			server.Close()
			return client, nil
		}
		return nil, errors.New("closed")
	})
	conn, err := dial(context.Background(), "tcp", host+":443")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if _, err := dial(context.Background(), "tcp", host+":443"); err == nil {
		t.Fatal("expected the failure of the ordinary dial")
	}
	if got := strings.Join(dialed, " "); got != "127.0.0.1:443 127.0.0.1:443 pinned.invalid:443" {
		t.Fatalf("dialed %s", got)
	}
}

func TestHostsFileNames(t *testing.T) {
	content := "# 0.0.0.0 commented.com\n0.0.0.0 ads.example ChatGPT.com # blocked\r\n"
	if !networkhealth.HostsFileNames(strings.NewReader(content), "chatgpt.com") || networkhealth.HostsFileNames(strings.NewReader(content), "commented.com") {
		t.Fatal("wrong names")
	}
}

func TestClaudeSidecarConnectionErrorIsRetriedInsideAnOpenStream(t *testing.T) {
	failure := errors.New(`received error while streaming: {"message":"Claude connection error: cannot reach api.anthropic.com"}`)
	if class, _, _ := llm.ClassifyAPIError(failure, false); class != llm.ErrorRetryable {
		t.Fatalf("class %v", class)
	}
	network := fakeNetwork{resolves: map[string]string{"example.com": "104.20.1.1"}}
	if got := network.checks().Diagnose(context.Background(), failure, "claude-sub", true); got.Host != "api.anthropic.com" || !got.NeedsReport() {
		t.Fatalf("diagnosis %+v", got)
	}
}

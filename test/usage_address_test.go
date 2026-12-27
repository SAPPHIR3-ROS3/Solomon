package test

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestReadSSHTarget(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"config": "# HostName 9.9.9.9\nInclude extra/*.conf\nHost devbox other\n  HostName 10.0.0.5\nHost devbox\n  HostName 10.0.0.6\n" +
			"Host quoted\n  hostname = \"10.0.0.7\" # note\nHost *.lab !skip.lab\n  HostName 10.0.0.8\n" +
			"Host jump\n  HostName inner\n  ProxyJump gate\nHost direct\n  ProxyJump none\n" +
			"Host early\n  HostName 10.0.0.9\nMatch user root\n  HostName 10.0.0.10\nMatch all\n  ProxyJump gate\n",
		"extra/one.conf": "Host included\n  HostName 10.0.0.11\n",
		"system":         "Host system\n  HostName 10.0.0.12\n",
	}
	for name, content := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string]webaccess.SSHTarget{
		"devbox":   {HostName: "10.0.0.5", Proxied: true},
		"quoted":   {HostName: "10.0.0.7", Proxied: true},
		"a.lab":    {HostName: "10.0.0.8", Proxied: true},
		"skip.lab": {Proxied: true, Unknown: true},
		"jump":     {HostName: "inner", Proxied: true},
		"direct":   {Unknown: true},
		"early":    {HostName: "10.0.0.9", Proxied: true},
		"included": {HostName: "10.0.0.11", Proxied: true},
		"Devbox":   {Proxied: true, Unknown: true},
	}
	for host, want := range cases {
		if got := webaccess.ReadSSHTarget(host, filepath.Join(dir, "config")); got != want {
			t.Errorf("%s: got %+v, want %+v", host, got, want)
		}
	}
	got := webaccess.ReadSSHTarget("system", filepath.Join(dir, "missing"), filepath.Join(dir, "system"))
	if got != (webaccess.SSHTarget{HostName: "10.0.0.12"}) {
		t.Errorf("system config: got %+v", got)
	}
}

func TestUsageShowsTheRealAddress(t *testing.T) {
	pending := firstUsagePending(t, "curl http://localhost:8080/health")
	address, err := netip.ParseAddr(pending.Address)
	if err != nil || !address.IsLoopback() {
		t.Fatalf("address %q", pending.Address)
	}
	for _, command := range []string{
		"ssh root@10.0.0.5 uptime",
		"curl https://secret.example.com/x",
		"ssh -F other localhost uptime",
		"ssh -o HostName=10.0.0.5 localhost uptime",
	} {
		if pending := firstUsagePending(t, command); pending.Address != "" {
			t.Errorf("%s: address %q", command, pending.Address)
		}
	}
}

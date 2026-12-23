package test

import (
	"context"
	"encoding/pem"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/proxyca"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

func TestManagedProxyUsesPersistentRoot(t *testing.T) {
	certDER, keyDER, err := proxyca.NewRoot("S-1-5-21-3", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	root, key, err := proxyca.ParseRoot(certDER, keyDER)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	webbridge.SetProxyCASourceForTest(func(context.Context) ([]byte, error) {
		calls++
		bundle, err := proxyca.Issue(root, key, time.Now())
		if err != nil {
			return nil, err
		}
		return bundle.Encode()
	})
	t.Cleanup(func() { webbridge.SetProxyCASourceForTest(nil) })
	for range 2 {
		ctx := webaccess.WithPolicy(context.Background(), "ask", nil)
		cmd := exec.CommandContext(ctx, os.Args[0])
		closeProxy, err := webbridge.Isolate(ctx, cmd)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(closeProxy)
		var certPath string
		for _, entry := range cmd.Env {
			if k, v, _ := strings.Cut(entry, "="); strings.EqualFold(k, "NODE_EXTRA_CA_CERTS") {
				certPath = v
			}
		}
		data, err := os.ReadFile(certPath)
		if err != nil {
			t.Fatal(err)
		}
		block, _ := pem.Decode(data)
		if block == nil || string(block.Bytes) != string(certDER) {
			t.Fatal("tools must trust the persistent root, not the intermediate")
		}
	}
	if calls != 1 {
		t.Fatalf("intermediate requested %d times; it must be cached", calls)
	}
}

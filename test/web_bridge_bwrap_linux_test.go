package test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

func TestManagedShellNetworkBubblewrapFallback(t *testing.T) {
	for _, tool := range []string{"curl", "bwrap"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires " + tool)
		}
	}
	t.Cleanup(webbridge.SetNamespaceLoopbackForTest(false))
	var requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, "broker response")
	}))
	defer target.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ctx = webaccess.WithPolicy(ctx, "ask", func(context.Context, webaccess.Request, string) error { return nil })
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestManagedShellNetwork$")
	cmd.Env = append(os.Environ(), "SOLOMON_TEST_ISOLATED_TARGET="+strings.TrimPrefix(target.URL, "http://"))
	close, err := webbridge.Isolate(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	if !strings.HasSuffix(cmd.Path, "bwrap") {
		t.Fatalf("fallback did not use Bubblewrap: %s", cmd.Path)
	}
	output, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "broker response") || requests.Load() != 2 {
		t.Fatalf("Bubblewrap fallback returned %v, %q, with %d requests", err, output, requests.Load())
	}
}

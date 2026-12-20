package windows_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"golang.org/x/sys/windows"
)

// TestWindowsManagedSchannel runs the curl.exe shipped with Windows under the
// managed command token. Schannel refuses tokens with restricting SIDs, so a
// regression shows up as SEC_E_NO_CREDENTIALS before any network traffic.
// The request also has to cross the HTTPS-inspecting proxy without -k.
func TestWindowsManagedSchannel(t *testing.T) {
	startFilterService(t)
	curl := filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe")
	if _, err := os.Stat(curl); err != nil {
		t.Skip("Windows curl.exe is unavailable")
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("schannel-ok"))
	}))
	defer server.Close()
	previous := networkhttp.DefaultClient
	networkhttp.DefaultClient = server.Client()
	t.Cleanup(func() { networkhttp.DefaultClient = previous })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	approved := make(chan string, 1)
	ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
		select {
		case approved <- req.URL:
		default:
		}
		return nil
	})
	// No -k: curl must trust the managed proxy CA through the CURL_HOME
	// configuration, because Schannel curl ignores CURL_CA_BUNDLE.
	cmd := exec.CommandContext(ctx, curl, "-sS", "--max-time", "10", server.URL+"/pack")
	cleanup, err := webbridge.Isolate(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.Token == 0 {
		t.Fatal("the managed command did not receive a dedicated token")
	}
	if restricted, err := windows.Token(cmd.SysProcAttr.Token).IsRestricted(); err != nil || restricted {
		t.Fatalf("the managed token must not carry restricting SIDs: restricted=%v err=%v", restricted, err)
	}
	output, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "schannel-ok") {
		t.Fatalf("Windows curl under the managed token: %v\n%s", err, output)
	}
	select {
	case url := <-approved:
		if url != server.URL+"/pack" {
			t.Fatalf("approval for %s, want %s/pack", url, server.URL)
		}
	default:
		t.Fatal("the request did not pass through the managed proxy")
	}
}

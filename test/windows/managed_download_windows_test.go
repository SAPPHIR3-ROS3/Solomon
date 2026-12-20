package windows_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

func TestWindowsManagedWebDownload(t *testing.T) {
	if url := os.Getenv("SOLOMON_TEST_DOWNLOAD_URL"); url != "" {
		if err := webbridge.RunRequest(context.Background(), []string{"-output", "download.bin", url}, os.Stdout); err != nil {
			t.Fatal(err)
		}
		return
	}
	startFilterService(t)
	payload := bytes.Repeat([]byte{0x5c}, 17<<20)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/pack", http.StatusFound)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer upstream.Close()
	old := networkhttp.DefaultClient
	networkhttp.DefaultClient = upstream.Client()
	t.Cleanup(func() { networkhttp.DefaultClient = old })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	approvals := make(chan string, 2)
	ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
		select {
		case approvals <- req.URL:
			return nil
		default:
			return fmt.Errorf("unexpected extra request to %s", req.URL)
		}
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWindowsManagedWebDownload$")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "SOLOMON_TEST_DOWNLOAD_URL="+upstream.URL+"/redirect")
	cleanup, err := webbridge.Isolate(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(cmd.Dir, "download.bin"))
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("download: %v, %d bytes", err, len(data))
	}
	if len(approvals) != 2 || <-approvals != upstream.URL+"/redirect" || <-approvals != upstream.URL+"/pack" {
		t.Fatal("expected approval for both URLs")
	}
}

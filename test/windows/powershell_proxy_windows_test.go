package windows_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
)

// Windows PowerShell 5.1 ignores HTTPS_PROXY by itself.
func TestWindowsPowerShellUsesManagedProxy(t *testing.T) {
	const user, password = "solomon", "p@ss:w/rd"
	for _, credentials := range []bool{false, true} {
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			want := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
			if credentials && r.Header.Get("Proxy-Authorization") != want {
				w.Header().Set("Proxy-Authenticate", `Basic realm="solomon"`)
				w.WriteHeader(http.StatusProxyAuthRequired)
				return
			}
			fmt.Fprintf(w, "proxied %s", r.URL)
		}))
		defer proxy.Close()
		address := proxy.URL
		if credentials {
			address = strings.Replace(address, "http://", "http://solomon:p%40ss%3Aw%2Frd@", 1)
		}
		const request = "(Invoke-WebRequest -UseBasicParsing -TimeoutSec 10 http://solomon-test.invalid/page).Content"
		for name, script := range map[string]string{
			"plain": request,
			"using": "# comment\nusing namespace System.Text\n" + request + "; [StringBuilder]::new('type').ToString()",
		} {
			t.Run(fmt.Sprintf("%s/credentials=%t", name, credentials), func(t *testing.T) {
				shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
				cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command", isolation.WithPowerShellProxyForTest(script))
				cmd.Env = append(os.Environ(), "HTTPS_PROXY="+address)
				out, err := cmd.CombinedOutput()
				if err != nil || !strings.Contains(string(out), "proxied http://solomon-test.invalid/page") {
					t.Fatalf("%v\n%s", err, out)
				}
			})
		}
	}
}

func TestWindowsPowerShellProxyKeepsScriptsValid(t *testing.T) {
	for _, script := range []string{
		"param($x = 1)\n$x", "# note\nparam($x)", "[CmdletBinding()]\nparam([string]$x)", "using namespace System.Text", "# only a comment", "",
	} {
		if got := isolation.WithPowerShellProxyForTest(script); got != script {
			t.Errorf("%q became %q", script, got)
		}
	}
	for script, header := range map[string]string{
		"$x = 1": "", "using namespace A; using module B\n$x": "using namespace A; using module B\n", "<# block #> $x": "", "params": "",
	} {
		got := isolation.WithPowerShellProxyForTest(script)
		if !strings.HasPrefix(got, header+"& {") || !strings.HasSuffix(got, "}; "+script[len(header):]) {
			t.Errorf("%q became %q", script, got)
		}
	}
}

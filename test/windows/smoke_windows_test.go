package windows_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/proxyca"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

// TestWindowsSmoke runs ordinary developer commands in every Windows shell
// mode the agent uses. The isolation tests prove what is blocked; this suite
// proves that normal work still succeeds: files, PowerShell modules, HTTPS
// clients that use Schannel or their own CA settings, git and package tools.
//
// Internet checks run only when this machine can reach the Internet directly.
// Set SOLOMON_SMOKE_OFFLINE=1 to skip them.
func TestWindowsSmoke(t *testing.T) {
	startFilterService(t)
	t.Setenv("SOLOMON_HOME", t.TempDir())
	if os.Getenv("SOLOMON_SMOKE_STRICT") == "1" {
		trustSmokeProxyCA(t)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "smoke-ok %s", r.URL.Path)
	}))
	defer server.Close()
	// The proxy must trust the local test server and the real Internet.
	roots, err := x509.SystemCertPool()
	if err != nil {
		t.Fatal(err)
	}
	roots.AddCert(server.Certificate())
	upstream := *previousTransport()
	upstream.TLSClientConfig = &tls.Config{RootCAs: roots}
	// example.com, a name in the test certificate, is the local server too:
	// .NET Framework never uses a proxy for loopback addresses.
	upstream.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == "example.com:443" {
			address = server.Listener.Addr().String()
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	previous := networkhttp.DefaultClient
	client := *previous
	client.Transport = &upstream
	networkhttp.DefaultClient = &client
	t.Cleanup(func() { networkhttp.DefaultClient = previous })
	online := os.Getenv("SOLOMON_SMOKE_OFFLINE") != "1" && directTCP() == nil
	// Solomon started from PowerShell 7 passes its module path on; Windows
	// PowerShell 5.1 must still load its own modules.
	t.Setenv("PSModulePath", strings.Join([]string{
		filepath.Join(os.Getenv("USERPROFILE"), "Documents", "PowerShell", "Modules"),
		filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "Modules"),
		filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "Modules"),
		filepath.Join(os.Getenv("ProgramFiles"), "WindowsPowerShell", "Modules"),
		filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "Modules"),
	}, string(filepath.ListSeparator)))

	for _, mode := range []struct {
		name  string
		level string
		host  bool
	}{
		{"host", "full", true},
		{"sandbox", "ask-execution", false},
	} {
		for _, shell := range smokeShells() {
			t.Run(mode.name+"/"+strings.TrimSuffix(filepath.Base(shell), ".exe"), func(t *testing.T) {
				root := filepath.Join(t.TempDir(), "smoke workspace")
				if err := os.Mkdir(root, 0o700); err != nil {
					t.Fatal(err)
				}
				run := func(t *testing.T, timeout time.Duration, script string) string {
					t.Helper()
					ctx, cancel := context.WithTimeout(context.Background(), timeout)
					defer cancel()
					ctx = usage.WithPolicy(ctx, usage.Policy{Level: mode.level, Backend: "internal", Root: root, Files: "workspace"})
					ctx = webaccess.WithPolicy(ctx, "ask", func(context.Context, webaccess.Request, string) error { return nil })
					cmd := exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'\n"+script)
					cmd.Dir = root
					cleanup, err := isolation.PrepareShell(ctx, cmd, mode.host, nil)
					if err != nil {
						t.Fatalf("prepare %s shell: %v", mode.name, err)
					}
					defer cleanup()
					out, err := isolation.CombinedOutput(cmd)
					if err != nil {
						t.Fatalf("%s (%s): %v\n%s", mode.name, filepath.Base(cmd.Path), err, strings.TrimSpace(string(out)))
					}
					return string(out)
				}
				expect := func(t *testing.T, out string, markers ...string) {
					t.Helper()
					for _, marker := range markers {
						if !strings.Contains(out, marker) {
							t.Fatalf("missing %q in output:\n%s", marker, strings.TrimSpace(out))
						}
					}
				}
				local := func(name string, check func(t *testing.T)) { t.Run(name, check) }
				internet := func(name string, check func(t *testing.T)) {
					t.Run("internet/"+name, func(t *testing.T) {
						if !online {
							t.Skip("no direct Internet access")
						}
						check(t)
					})
				}
				tool := func(t *testing.T, name string) {
					t.Helper()
					if _, err := exec.LookPath(name); err != nil {
						t.Skipf("%s is not installed", name)
					}
				}

				local("files", func(t *testing.T) {
					expect(t, run(t, time.Minute, `
New-Item -ItemType Directory -Path 'sub dir' | Out-Null
Set-Content -LiteralPath 'sub dir\a.txt' -Value 'file-ok'
Copy-Item -LiteralPath 'sub dir\a.txt' -Destination 'b.txt'
Get-Content -LiteralPath 'b.txt'
Remove-Item -LiteralPath 'sub dir' -Recurse
if (Test-Path -LiteralPath 'sub dir') { throw 'delete failed' }
'delete-ok'`), "file-ok", "delete-ok")
				})
				local("powershell-modules", func(t *testing.T) {
					expect(t, run(t, time.Minute, `
Set-Content -LiteralPath 'm.txt' -Value 'module'
$null = Get-Acl -LiteralPath 'm.txt'
(Get-FileHash -LiteralPath 'm.txt' -Algorithm SHA256).Algorithm
Compress-Archive -LiteralPath 'm.txt' -DestinationPath 'm.zip'
Expand-Archive -LiteralPath 'm.zip' -DestinationPath 'unzipped'
Get-Content -LiteralPath 'unzipped\m.txt'
'{"a":1}' | ConvertFrom-Json | ConvertTo-Json -Compress`), "SHA256", "module", `{"a":1}`)
				})
				local("child-processes", func(t *testing.T) {
					expect(t, run(t, time.Minute, `
cmd.exe /c echo cmd-ok
# Start-Process fails when the child ends before it opens it: ping keeps it alive.
$p = Start-Process -FilePath cmd.exe -ArgumentList '/c','ping -n 2 127.0.0.1 >nul & exit 7' -Wait -PassThru -NoNewWindow
"exit-$($p.ExitCode)"`), "cmd-ok", "exit-7")
				})
				local("background-jobs", func(t *testing.T) {
					expect(t, run(t, time.Minute, `$j = Start-Job -ScriptBlock { "job-$($PWD.ProviderPath -ne '')" }
if (-not (Wait-Job $j -Timeout 40)) { throw 'job timed out' }
Receive-Job $j`), "job-True")
				})
				local("python-tempfile", func(t *testing.T) {
					tool(t, "python.exe")
					// Python 3.12.4+ creates 0o700 directories with a DACL the
					// AppContainer cannot use unless Solomon's sitecustomize applies.
					expect(t, run(t, time.Minute, `python -c "import tempfile, pathlib; d = pathlib.Path(tempfile.mkdtemp()); (d / 'x').write_text('tmp-ok'); print((d / 'x').read_text())"`), "tmp-ok")
				})
				local("curl-https", func(t *testing.T) {
					expect(t, run(t, time.Minute, `& "$env:SystemRoot\System32\curl.exe" -sS --fail --max-time 20 '`+server.URL+`/curl'
if ($LASTEXITCODE) { throw "curl exit $LASTEXITCODE" }`), "smoke-ok /curl")
				})
				local("invoke-webrequest-https", func(t *testing.T) {
					knownCertificateStoreGap(t)
					expect(t, run(t, time.Minute, `(Invoke-WebRequest -UseBasicParsing -TimeoutSec 20 -Uri 'https://example.com/iwr').Content`), "smoke-ok /iwr")
				})
				local("git", func(t *testing.T) {
					tool(t, "git.exe")
					expect(t, run(t, time.Minute, `
$solomonInit = git init -q repo 2>&1
if ($LASTEXITCODE) {
	# Explain a sandbox-only failure: what git sees as its directory and
	# which ancestors the sandbox cannot inspect.
	$solomonInit
	"net-cwd=$([Environment]::CurrentDirectory) ps-cwd=$($PWD.ProviderPath) cmd-cwd=$(cmd.exe /c cd)"
	"TEMP=$env:TEMP USERPROFILE=$env:USERPROFILE HOME=$env:HOME"
	$solomonDir = [IO.DirectoryInfo]::new([Environment]::CurrentDirectory)
	while ($solomonDir) {
		try { $null = $solomonDir.Attributes; $attributes = 'attributes-ok' } catch { $attributes = $_.Exception.GetType().Name }
		try { $null = $solomonDir.GetFileSystemInfos() | Select-Object -First 1; $list = 'list-ok' } catch { $list = $_.Exception.GetType().Name }
		"$($solomonDir.FullName): $attributes $list"
		$solomonDir = $solomonDir.Parent
	}
	$env:GIT_TRACE_SETUP = 1; $env:GIT_TRACE = 1
	git rev-parse --git-dir 2>&1
	throw 'git init'
}
Set-Content -LiteralPath 'repo\x.txt' -Value 'x'
git -C repo add x.txt; if ($LASTEXITCODE) { throw 'git add' }
git -C repo -c user.name=Smoke -c user.email=smoke@example.invalid commit -q -m smoke-commit; if ($LASTEXITCODE) { throw 'git commit' }
git -C repo log --oneline`), "smoke-commit")
				})

				internet("curl", func(t *testing.T) {
					expect(t, run(t, 90*time.Second, `& "$env:SystemRoot\System32\curl.exe" -sS -o NUL -w 'HTTP %{http_code}' --max-time 30 https://www.google.com/`), "HTTP 200")
				})
				internet("invoke-webrequest", func(t *testing.T) {
					knownCertificateStoreGap(t)
					expect(t, run(t, 90*time.Second, `"HTTP $((Invoke-WebRequest -UseBasicParsing -TimeoutSec 30 -Uri 'https://www.google.com/').StatusCode)"`), "HTTP 200")
				})
				internet("git-https", func(t *testing.T) {
					tool(t, "git.exe")
					expect(t, run(t, 2*time.Minute, `git ls-remote https://github.com/git/git.git HEAD; if ($LASTEXITCODE) { throw "git exit $LASTEXITCODE" }`), "HEAD")
				})
				internet("git-https-schannel", func(t *testing.T) {
					tool(t, "git.exe")
					expect(t, run(t, 2*time.Minute, `git -c http.sslBackend=schannel ls-remote https://github.com/git/git.git HEAD; if ($LASTEXITCODE) { throw "git exit $LASTEXITCODE" }`), "HEAD")
				})
				internet("npm", func(t *testing.T) {
					tool(t, "npm.cmd")
					expect(t, run(t, 2*time.Minute, `$v = npm view left-pad version; if ($LASTEXITCODE) { throw "npm exit $LASTEXITCODE" }; "npm-$v"`), "npm-1.")
				})
				internet("pip", func(t *testing.T) {
					tool(t, "python.exe")
					expect(t, run(t, 3*time.Minute, `python -m pip download --disable-pip-version-check --no-deps -q -d pipdl six; if ($LASTEXITCODE) { throw "pip exit $LASTEXITCODE" }
(Get-ChildItem pipdl).Count`), "1")
				})
			})
		}
	}
}

// knownCertificateStoreGap skips the .NET HTTPS checks unless the proxy CA is
// trusted by the Windows certificate store: Invoke-WebRequest, .NET and winget
// ignore SSL_CERT_FILE and CURL_HOME. SOLOMON_SMOKE_STRICT=1 runs them with
// a test root in LocalMachine\Root (see trustSmokeProxyCA).
func knownCertificateStoreGap(t *testing.T) {
	t.Helper()
	if os.Getenv("SOLOMON_SMOKE_STRICT") != "1" {
		t.Skip("the proxy CA is trusted by the Windows store only in strict mode (SOLOMON_SMOKE_STRICT=1)")
	}
}

// trustSmokeProxyCA does what solomonh does for the daemon: a root in
// LocalMachine\Root, intermediates signed by it for the managed proxy. The
// test process is not a daemon solomonh launched, so it cannot ask the vault.
func trustSmokeProxyCA(t *testing.T) {
	t.Helper()
	const owner = "smoke-test"
	certDER, keyDER, err := proxyca.NewRoot(owner, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	root, key, err := proxyca.ParseRoot(certDER, keyDER)
	if err != nil {
		t.Fatal(err)
	}
	if err := (proxyca.Store{}).Install(certDER); err != nil {
		t.Fatalf("trust the test proxy root: %v", err)
	}
	webbridge.SetProxyCASourceForTest(func(context.Context) ([]byte, error) {
		bundle, err := proxyca.Issue(root, key, time.Now())
		if err != nil {
			return nil, err
		}
		return bundle.Encode()
	})
	t.Cleanup(func() {
		webbridge.SetProxyCASourceForTest(nil)
		if err := (proxyca.Store{}).Prune(owner, nil); err != nil {
			t.Errorf("remove the test proxy root: %v", err)
		}
	})
}

func previousTransport() *http.Transport {
	if transport, ok := networkhttp.DefaultClient.Transport.(*http.Transport); ok {
		return transport.Clone()
	}
	return http.DefaultTransport.(*http.Transport).Clone()
}

func smokeShells() []string {
	shells := []string{filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")}
	if pwsh, err := exec.LookPath("pwsh.exe"); err == nil {
		shells = append(shells, pwsh)
	}
	return shells
}

package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/keeper"
)

const (
	vaultKeeperChild  = "vault-keeper-child"
	vaultKeeperDirEnv = "SOLOMON_TEST_KEEPER_DIR"
	keeperTag         = "v2026.1.1"
)

func runVaultKeeperChild() error {
	client := vaultClient(vaultsvc.NewService(), vaultsvc.Caller{User: "me", Dir: os.Getenv(vaultKeeperDirEnv)})
	return keeper.Serve(context.Background(), func(context.Context) (http.Handler, error) {
		return server.KeeperHandlerForTest(client), nil
	})
}

func placeKeeperRelease(t *testing.T, home string) {
	t.Helper()
	sources := keeper.Sources
	keeper.Sources = nil
	t.Cleanup(func() { keeper.Sources = sources })
	name := "solomon"
	if filepath.Ext(os.Args[0]) == ".exe" {
		name += ".exe"
	}
	path := filepath.Join(home, "vault-keeper", keeperTag, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("release"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func startTestKeeper(t *testing.T) (*httptest.Server, *vault.Client) {
	t.Helper()
	home := os.Getenv("SOLOMON_HOME")
	placeKeeperRelease(t, home)
	vaultDir := t.TempDir()
	children := make(chan *exec.Cmd, 4)
	ctx, cancel := context.WithCancel(t.Context())
	reloaded := make(chan struct{}, 1)
	changed := func() {
		select {
		case reloaded <- struct{}{}:
		default:
		}
	}
	k := &keeper.Keeper{Context: ctx, Home: home, Changed: changed, Launch: func(_ context.Context, launch vault.Launch) (int, error) {
		if launch.Version != keeperTag || strings.Join(launch.Args, " ") != "server keeper" {
			t.Errorf("launch = %+v", launch)
		}
		child := exec.Command(os.Args[0], vaultKeeperChild)
		child.Env = append(launch.Env, vaultKeeperDirEnv+"="+vaultDir)
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			return 0, err
		}
		children <- child
		return child.Process.Pid, nil
	}}
	daemon := httptest.NewServer(server.StartKeepingForTest(k))
	if _, err := k.Base(t.Context()); err != nil {
		t.Fatal(err)
	}
	<-reloaded
	child := <-children
	t.Cleanup(func() {
		cancel()
		done := make(chan error, 1)
		go func() { done <- child.Wait() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the keeper outlived its daemon")
			_ = child.Process.Kill()
		}
		daemon.Close()
		server.StopKeepingForTest()
	})
	return daemon, vaultClient(vaultsvc.NewService(), vaultsvc.Caller{User: "me", Dir: vaultDir})
}

func TestDevelopmentDaemonUsesTheVaultThroughAKeeper(t *testing.T) {
	seen := make(chan string, 4)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Get("Authorization")
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	path := writeConfig(t, "setting_of_a_newer_build = \"kept\"\n[providers.local]\nbase_url = \""+upstream.URL+"/v1\"\napi_key = \"sk-plain\"\n")
	daemon, stored := startTestKeeper(t)

	root := mustLoad(t)
	key := config.ProviderSecretKey("local", config.SecretAPIKey)
	root = mustLoad(t)
	if got := config.ProviderByName(root, "local").APIKey; !vault.IsPlaceholder(got) {
		t.Fatalf("the daemon received %q", got)
	}
	if value, err := stored.Get(t.Context(), key); err != nil || value != "sk-plain" {
		t.Fatalf("vault = %q, %v", value, err)
	}
	assertNoPending(t, path, "sk-plain")

	send := func(base func(string) (*http.Request, error)) string {
		request, err := base(upstream.URL + "/v1/chat")
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+vault.Placeholder(key, ""))
		response, err := networkhttp.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return <-seen
	}
	get := func(target string) (*http.Request, error) { return http.NewRequest(http.MethodGet, target, nil) }
	if got := send(get); got != "Bearer sk-plain" {
		t.Fatalf("upstream saw %q", got)
	}

	config.ProviderByName(root, "local").APIKey = "sk-new"
	mustSave(t, root)
	assertNoPending(t, path, "sk-new")
	if got := send(get); got != "Bearer sk-new" {
		t.Fatalf("upstream saw %q after a new key", got)
	}

	response, err := http.Get(daemon.URL + "/__solomon/vault")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var status server.VaultStatus
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil || !status.Available || len(status.Keys) != 1 {
		t.Fatalf("status = %+v, %v", status, err)
	}
	server.SetDaemonForTest(daemon.URL)
	t.Cleanup(func() { server.SetDaemonForTest("") })
	request, _ := http.NewRequest(http.MethodGet, daemon.URL+"/__solomon/vault/secrets", nil)
	request.Header.Set("Origin", daemon.URL)
	browser, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	browser.Body.Close()
	if browser.StatusCode != http.StatusForbidden {
		t.Fatalf("browser request = %d", browser.StatusCode)
	}
}

func TestKeeperLeavesConfigurationToTheDaemon(t *testing.T) {
	text := "setting_of_a_newer_build = \"kept\"\npending_vault_secrets = [\"" + config.ProviderSecretKey("sub", config.SecretOAuthRefresh) + "\"]\n" + pendingConfig + "oauth_refresh_token = \"stale\"\n"
	path := writeConfig(t, text)
	key := config.ProviderSecretKey("sub", config.SecretOAuthRefresh)
	backend := &memorySecrets{entries: map[string]string{key: "current"}}
	useSecrets(t, backend)
	config.KeepVaultOnly(true)
	t.Cleanup(func() { config.KeepVaultOnly(false) })

	root := mustLoad(t)
	p := config.ProviderByName(root, "sub")
	if p.OAuthRefreshToken != "current" || backend.entries[key] != "current" {
		t.Fatalf("a value of config.toml reached the keeper: %q, vault %q", p.OAuthRefreshToken, backend.entries[key])
	}
	p.OAuthRefreshToken, p.OAuthAccessToken, p.OAuthExpiresAt = "renewed", "access", "2099-01-01T00:00:00Z"
	mustSave(t, root)
	if backend.entries[key] != "renewed" {
		t.Fatalf("vault = %q", backend.entries[key])
	}
	if data, _ := os.ReadFile(path); string(data) != text {
		t.Fatalf("the keeper rewrote config.toml:\n%s", data)
	}
	if got := config.ProviderByName(mustLoad(t), "sub").OAuthExpiresAt; got != "2099-01-01T00:00:00Z" {
		t.Fatalf("expiry = %q", got)
	}
}

func TestKeeperReportsWhyItCannotStart(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	home := os.Getenv("SOLOMON_HOME")
	placeKeeperRelease(t, home)
	k := &keeper.Keeper{Context: t.Context(), Home: home, Launch: func(context.Context, vault.Launch) (int, error) {
		return 0, errors.New("service stopped")
	}}
	if _, err := k.Base(t.Context()); err == nil || !strings.Contains(err.Error(), "service stopped") {
		t.Fatalf("error = %v", err)
	}
}

func TestKeeperComesFromTheNewestReleaseThatSupportsIt(t *testing.T) {
	home := t.TempDir()
	sources, download := keeper.Sources, keeper.Download
	t.Cleanup(func() { keeper.Sources, keeper.Download = sources, download })
	const stable, nightly = "v2026.1.1", "v2026.1.2"
	tag := func(name string) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { return name, nil }
	}
	keeper.Sources = []func(context.Context) (string, error){tag(stable)}
	downloads := map[string]int{}
	keeper.Download = func(_ context.Context, tag, path string, _ io.Writer) error {
		downloads[tag]++
		content := "old release"
		if tag == nightly {
			content = "binary " + keeper.Protocol
		}
		return os.WriteFile(path, []byte(content), 0o700)
	}
	for range 2 {
		if err := keeper.Prepare(t.Context(), home, nil); !errors.Is(err, keeper.ErrNoRelease) {
			t.Fatalf("error = %v", err)
		}
	}
	if downloads[stable] != 1 {
		t.Fatalf("an unsupported release was downloaded %d times", downloads[stable])
	}
	keeper.Sources = append(keeper.Sources, tag(nightly))
	for range 2 {
		if err := keeper.Prepare(t.Context(), home, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, got := keeper.Cached(home); got != nightly || downloads[nightly] != 1 || !updater.IsReleaseTag(got) {
		t.Fatalf("cached = %q, downloads = %v", got, downloads)
	}
}

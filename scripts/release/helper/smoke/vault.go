//go:build windows || linux || darwin

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/service"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/gofrs/flock"
)

const (
	smokeProvider = "HelperSmoke"
	vaultRoute    = "/__solomon/vault/relay"
	// Helpers up to this release served only the Solomon of the current
	// release.
	lastCurrentOnly = "v2026.1215.0"
)

// vaultCheck stores a key through a signed Solomon and follows it: the key
// must leave config.toml, reach only its provider, stay closed to other
// processes, and survive every change of helper.
type vaultCheck struct {
	solomon  string // empty: this Solomon has no vault
	tag      string
	provider string
	key      string
	seeded   bool
	server   net.Listener
	seen     chan string
}

func newVaultCheck(ctx context.Context, tag string, manifest []byte) (*vaultCheck, error) {
	check := &vaultCheck{tag: tag, provider: smokeProvider, key: rand.Text(), seen: make(chan string, 1)}
	path := os.Getenv("SOLOMON_BIN")
	if path == "" {
		var err error
		if path, err = downloadSolomon(ctx, tag, manifest); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(data, []byte(vaultMarker())) {
		fmt.Printf("Solomon %s has no vault: only the helper itself is checked.\n", tag)
		return check, nil
	}
	return check, check.use(path)
}

// use makes path the Solomon of the check and starts its provider.
func (v *vaultCheck) use(path string) error {
	v.solomon = path
	if v.server != nil {
		return nil
	}
	var err error
	if v.server, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
		return err
	}
	go func() {
		_ = http.Serve(v.server, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case v.seen <- r.Header.Get("Authorization"):
			default:
			}
			_, _ = io.WriteString(w, "ok")
		}))
	}()
	return nil
}

// checkNightly goes on with the nightly tag, as a user who switches to it, with
// the installed helper.
func (v *vaultCheck) checkNightly(ctx context.Context, tag string) error {
	manifest, _, err := updater.ReleaseManifest(ctx, tag)
	if err != nil {
		return err
	}
	path, err := downloadSolomon(ctx, tag, manifest)
	if err != nil {
		return err
	}
	if err := v.use(path); err != nil {
		return err
	}
	if err := v.restartDaemon(ctx); err != nil {
		return fmt.Errorf("start %s: %w", tag, err)
	}
	if err := v.check(ctx); err != nil {
		return fmt.Errorf("%s: %w", tag, err)
	}
	fmt.Printf("%s: ok, with the vault\n", tag)
	return nil
}

func downloadSolomon(ctx context.Context, tag string, manifest []byte) (string, error) {
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	asset := fmt.Sprintf("solomon-%s-%s-%s%s", tag, runtime.GOOS, runtime.GOARCH, suffix)
	response, err := updater.DownloadReleaseAsset(ctx, tag, asset)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", asset, response.Status)
	}
	dir, err := os.MkdirTemp("", "helper-smoke-*")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "solomon"+suffix)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(file, response.Body)
	if err := errors.Join(err, file.Close()); err != nil {
		return "", err
	}
	digest, err := updater.FileSHA256(path)
	if err != nil {
		return "", err
	}
	if !strings.Contains(string(manifest), digest+"  "+asset) {
		return "", fmt.Errorf("%s does not match the signed manifest", asset)
	}
	return path, nil
}

// vaultMarker is in every Solomon that uses the vault on this system.
func vaultMarker() string {
	switch runtime.GOOS {
	case "linux":
		return "/run/solomon/vault.sock"
	case "darwin":
		return "/private/var/db/solomon/vault.sock"
	}
	return vaultRoute
}

// hasService reports whether the helper has a service: on Linux and macOS the
// first ones had none.
func hasService(helper string) bool {
	data, err := os.ReadFile(helper)
	return err == nil && bytes.Contains(data, []byte(service.InstallCommand))
}

func (v *vaultCheck) servedBy(release install.Release) bool {
	installed, err := agentpermissions.InstalledHelper()
	return v.solomon != "" && err == nil && hasService(installed) && (release.Tag == v.tag || updater.IsNewerRelease(release.Tag, lastCurrentOnly))
}

func (v *vaultCheck) check(ctx context.Context) error {
	if !v.seeded {
		if err := v.seed(ctx); err != nil {
			return fmt.Errorf("store a key: %w", err)
		}
		v.seeded = true
	}
	name := config.ProviderSecretKey(v.provider, "api_key")
	// The restarted service may need a moment.
	var status string
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		if status, err = v.run(ctx, "vault", "status"); err == nil && strings.Contains(status, name) {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil || !strings.Contains(status, name) {
		return fmt.Errorf("the vault does not list the key: %v\n%s\n%s", err, status, daemonLog())
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	lock := flock.New(filepath.Join(filepath.Dir(path), "config.lock"))
	if err := lock.RLock(); err != nil {
		return fmt.Errorf("lock config for verification: %w", err)
	}
	data, err := os.ReadFile(path)
	if err := errors.Join(err, lock.Unlock()); err != nil {
		return fmt.Errorf("verify config.toml: %w", err)
	}
	if bytes.Contains(data, []byte(v.key)) {
		return errors.New("the key is still readable in config.toml")
	}
	if err := v.relay(ctx, name); err != nil {
		return err
	}
	// This process was not started by solomonh.
	if _, err := vault.Default().Get(ctx, name); !errors.Is(err, vault.ErrDenied) {
		return fmt.Errorf("a foreign process was not refused: %v", err)
	}
	return nil
}

func (v *vaultCheck) seed(ctx context.Context) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(file, "\n[providers.%s]\nbase_url = 'http://%s/v1/'\napi_key = '%s'\napi_protocol = 'openai'\nauth_kind = 'api_key'\n", v.provider, v.server.Addr(), v.key)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return v.restartDaemon(ctx)
}

func (v *vaultCheck) restartDaemon(ctx context.Context) error {
	if v.solomon == "" {
		return nil
	}
	output, err := v.run(ctx, "server", "restart")
	if err != nil {
		return fmt.Errorf("%w\n%s", err, output)
	}
	return nil
}

// relay sends the placeholder through the daemon, as every Solomon process
// other than the daemon does; the provider must receive the key.
func (v *vaultCheck) relay(ctx context.Context, name string) error {
	status, err := v.run(ctx, "server", "status")
	if err != nil {
		return err
	}
	match := regexp.MustCompile(`(?m)^url: (http://\S+)`).FindStringSubmatch(status)
	if match == nil {
		return fmt.Errorf("the daemon does not run:\n%s", status)
	}
	headers, err := json.Marshal(http.Header{"Authorization": {"Bearer " + vault.Placeholder(name, "")}})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, match[1]+vaultRoute, http.NoBody)
	if err != nil {
		return err
	}
	request.Header.Set("X-Solomon-Relay-Method", http.MethodGet)
	request.Header.Set("X-Solomon-Relay-URL", "http://"+v.server.Addr().String()+"/v1/models")
	request.Header.Set("X-Solomon-Relay-Headers", base64.StdEncoding.EncodeToString(headers))
	select {
	case <-v.seen:
	default:
	}
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	select {
	case got := <-v.seen:
		if got != "Bearer "+v.key {
			return fmt.Errorf("the provider received a wrong key")
		}
		return nil
	default:
		return fmt.Errorf("the provider received nothing: %s %s", response.Status, body)
	}
}

func (v *vaultCheck) run(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, v.solomon, args...)
	// The daemon may inherit the output: do not wait for it to close.
	command.WaitDelay = 2 * time.Second
	output, err := command.CombinedOutput()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return string(output), err
}

func (v *vaultCheck) close() {
	if v.solomon != "" {
		_, _ = v.run(context.Background(), "server", "stop")
		_ = v.server.Close()
	}
}

func configPath() (string, error) {
	home, err := paths.SolomonHome()
	return filepath.Join(home, "config.toml"), err
}

// daemonLog returns the reason solomonh refused a daemon, if it did.
func daemonLog() string {
	home, err := paths.SolomonHome()
	if err != nil {
		return ""
	}
	var lines []string
	_ = filepath.WalkDir(filepath.Join(home, "logs"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		data, _ := os.ReadFile(path)
		for _, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "solomonh did not start the daemon") {
				lines = append(lines, line)
			}
		}
		return nil
	})
	return strings.Join(lines, "\n")
}

func serviceReady(installed string) error {
	if !hasService(installed) {
		return nil
	}
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		if err = service.Ready(installed); err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return err
}

func restartService() error {
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	line := []string{installed, "services", "restart"}
	if runtime.GOOS != "windows" {
		if line, err = agentpermissions.RootCommand(line...); err != nil {
			return err
		}
	}
	output, err := exec.Command(line[0], line[1:]...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n%s", err, output)
	}
	return nil
}

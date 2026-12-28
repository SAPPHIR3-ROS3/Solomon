// Command smoke tries signed solomonh binaries on a CI runner with the client
// code users run: candidate before they are published, published afterwards.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const usage = "usage: smoke candidate <assets-dir> <tag> | smoke published <tag> <revision> | smoke nightly <tag>"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return fmt.Errorf("this check replaces the installed helper and runs only on a CI runner")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	switch {
	case len(args) == 2 && args[0] == "nightly":
		return nightly(ctx, args[1])
	case len(args) == 3 && args[0] == "candidate":
		return candidate(ctx, args[1], args[2])
	case len(args) == 3 && args[0] == "published":
		revision, err := strconv.Atoi(args[2])
		if err != nil {
			return err
		}
		return published(ctx, args[1], revision)
	}
	return fmt.Errorf("%s", usage)
}

type helper struct {
	release install.Release
	path    string
}

// candidate installs the signed helper in dir over the published one, goes
// back and returns, checking that the vault keeps working.
func candidate(ctx context.Context, dir, tag string) error {
	next, manifest, err := readCandidate(dir, tag)
	if err != nil {
		return err
	}
	if err := checkVersion(next.path, next.release); err != nil {
		return fmt.Errorf("candidate: %w", err)
	}
	if !hasService(next.path) {
		return errors.New("installers do not find the service in the candidate")
	}
	// What users have now: the newest published helper.
	if err := install.PermissionHelper(ctx, os.Stdout); err != nil {
		return fmt.Errorf("install the published helper: %w", err)
	}
	release, err := install.Latest(ctx)
	if err != nil {
		return err
	}
	previous := helper{release: release}
	if previous.path, err = executable(install.Download(ctx, release, nil)); err != nil {
		return err
	}
	defer os.Remove(previous.path)
	policy, err := agentpermissions.Read()
	if err != nil {
		return err
	}
	vault, err := newVaultCheck(ctx, tag, manifest)
	if err != nil {
		return err
	}
	defer vault.close()
	check := func(step string, installed helper) error {
		if err := checkInstalled(installed); err != nil {
			return fmt.Errorf("%s: %w", step, err)
		}
		if current, err := agentpermissions.Read(); err != nil || current.Digest() != policy.Digest() {
			return fmt.Errorf("%s: Agent Permissions changed: %v", step, err)
		}
		if !vault.servedBy(installed.release) {
			fmt.Printf("%s: ok\n", step)
			return nil
		}
		if err := vault.check(ctx); err != nil {
			return fmt.Errorf("%s: %w", step, err)
		}
		fmt.Printf("%s: ok, with the vault\n", step)
		return nil
	}
	replace := func(step string, item helper) error {
		if err := install.InstallStaged(ctx, item.path, item.release, install.TerminalElevation, os.Stdout); err != nil {
			return fmt.Errorf("%s: %w", step, err)
		}
		return check(step, item)
	}
	if err := check("published "+previous.release.Label(), previous); err != nil {
		return err
	}
	if err := replace("update to "+next.release.Label(), next); err != nil {
		return err
	}
	if err := restartService(); err != nil {
		return fmt.Errorf("restart the service: %w", err)
	}
	if err := check("service restart", next); err != nil {
		return err
	}
	if err := vault.restartDaemon(ctx); err != nil {
		return fmt.Errorf("restart the daemon: %w", err)
	}
	if err := check("daemon restart", next); err != nil {
		return err
	}
	if previous.release.Digest != next.release.Digest {
		if err := replace("back to "+previous.release.Label(), previous); err != nil {
			return err
		}
		if err := replace("again to "+next.release.Label(), next); err != nil {
			return err
		}
	}
	if err := vault.checkDevelopment(ctx, tag); err != nil {
		return err
	}
	tag, err = updater.LatestNightlyTag(ctx)
	if errors.Is(err, updater.ErrNoNightly) {
		return nil
	}
	if err != nil {
		return err
	}
	return vault.checkNightly(ctx, tag)
}

// nightly checks that the helper users have, the newest one of the stable
// release, serves the vault to a published nightly.
func nightly(ctx context.Context, tag string) error {
	if err := install.PermissionHelper(ctx, os.Stdout); err != nil {
		return fmt.Errorf("install the published helper: %w", err)
	}
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if err := serviceReady(installed); err != nil {
		return err
	}
	vault := &vaultCheck{tag: tag, provider: smokeProvider, key: rand.Text(), seen: make(chan string, 1)}
	defer vault.close()
	if err := vault.checkNightly(ctx, tag); err != nil {
		return err
	}
	return vault.checkDevelopment(ctx, tag)
}

// readCandidate verifies the manifest in dir and returns its newest helper for
// this platform, which must be in dir too.
func readCandidate(dir, tag string) (helper, []byte, error) {
	manifest, err := os.ReadFile(filepath.Join(dir, "checksums.txt"))
	if err != nil {
		return helper{}, nil, err
	}
	signature, err := os.ReadFile(filepath.Join(dir, "checksums.txt.sig"))
	if err != nil {
		return helper{}, nil, err
	}
	if err := updater.VerifyManifestSignature(manifest, signature); err != nil {
		return helper{}, nil, err
	}
	release, ok := install.ParseRelease(tag, manifest, runtime.GOOS, runtime.GOARCH)
	if !ok {
		return helper{}, nil, fmt.Errorf("the candidate has no %s/%s helper", runtime.GOOS, runtime.GOARCH)
	}
	path, err := filepath.Abs(filepath.Join(dir, release.Asset))
	if err != nil {
		return helper{}, nil, err
	}
	if digest, err := updater.FileSHA256(path); err != nil || digest != release.Digest {
		return helper{}, nil, fmt.Errorf("%s does not match the signed manifest: %v", release.Asset, err)
	}
	return helper{release, path}, manifest, os.Chmod(path, 0o755)
}

// published checks that clients see the revision, with the digests that were
// tried as candidate.
func published(ctx context.Context, tag string, revision int) error {
	release, err := waitForRevision(ctx, tag, revision)
	if err != nil {
		return err
	}
	if err := install.PermissionHelper(ctx, os.Stdout); err != nil {
		return fmt.Errorf("install helper: %w", err)
	}
	if err := checkInstalled(helper{release: release}); err != nil {
		return err
	}
	status, err := install.Check(ctx)
	if err != nil {
		return err
	}
	if status.UpdateAvailable || status.CurrentRevision != revision {
		return fmt.Errorf("installed helper reports revision %d, update available %t", status.CurrentRevision, status.UpdateAvailable)
	}
	fmt.Printf("Published helper %s verified\n", release.Label())
	return nil
}

func waitForRevision(ctx context.Context, tag string, revision int) (install.Release, error) {
	var last error
	for attempt := 0; attempt < 30; attempt++ {
		release, err := install.Latest(ctx)
		switch {
		case err != nil:
			last = err
		case release.Tag != tag || release.Revision != revision:
			last = fmt.Errorf("latest helper is %s, want %s r%d", release.Label(), tag, revision)
		default:
			return release, nil
		}
		time.Sleep(5 * time.Second)
	}
	return install.Release{}, last
}

func checkInstalled(want helper) error {
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if digest, err := updater.FileSHA256(installed); err != nil || digest != want.release.Digest {
		return fmt.Errorf("the installed helper is not %s: %v", want.release.Label(), err)
	}
	if err := checkVersion(installed, want.release); err != nil {
		return err
	}
	return serviceReady(installed)
}

func checkVersion(path string, release install.Release) error {
	output, err := exec.Command(path, "version").Output()
	if err != nil {
		return err
	}
	want := fmt.Sprintf("solomonh %s r%d", release.Tag, release.Revision)
	if got := strings.TrimSpace(string(output)); got != want {
		return fmt.Errorf("version %q, want %q", got, want)
	}
	return nil
}

// executable makes a downloaded file runnable.
func executable(path string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		if err := os.Rename(path, path+".exe"); err != nil {
			return "", err
		}
		path += ".exe"
	}
	return path, os.Chmod(path, 0o755)
}

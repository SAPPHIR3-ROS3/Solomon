package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: smoke <tag> <revision>")
	}
	tag := args[0]
	revision, err := strconv.Atoi(args[1])
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	release, err := waitForRevision(ctx, tag, revision)
	if err != nil {
		return err
	}
	staged, err := install.Download(ctx, release, nil)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	if runtime.GOOS == "windows" {
		if err := os.Rename(staged, staged+".exe"); err != nil {
			return err
		}
		staged += ".exe"
		defer os.Remove(staged)
	}
	if err := os.Chmod(staged, 0o755); err != nil {
		return err
	}
	want := fmt.Sprintf("solomonh %s r%d", tag, revision)
	if err := checkVersion(staged, want); err != nil {
		return fmt.Errorf("downloaded helper: %w", err)
	}
	if err := install.PermissionHelper(ctx, os.Stdout); err != nil {
		return fmt.Errorf("install helper: %w", err)
	}
	installed, err := agentpermissions.InstalledHelper()
	if err != nil {
		return err
	}
	if err := install.VerifyInstalled(ctx, installed); err != nil {
		return err
	}
	if err := checkVersion(installed, want); err != nil {
		return fmt.Errorf("installed helper: %w", err)
	}
	status, err := install.Check(ctx)
	if err != nil {
		return err
	}
	if status.UpdateAvailable || status.CurrentRevision != revision {
		return fmt.Errorf("installed helper reports revision %d, update available %t", status.CurrentRevision, status.UpdateAvailable)
	}
	fmt.Printf("Helper %s verified on %s/%s\n", release.Label(), runtime.GOOS, runtime.GOARCH)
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

func checkVersion(path, want string) error {
	output, err := exec.Command(path, "version").Output()
	if err != nil {
		return err
	}
	if got := strings.TrimSpace(string(output)); got != want {
		return fmt.Errorf("version %q, want %q", got, want)
	}
	return nil
}

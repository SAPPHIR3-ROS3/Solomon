//go:build windows || linux || darwin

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
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/keeper"
)

const lastWithoutKeeper = "nightly-2026-12-28"

func (v *vaultCheck) checkDevelopment(ctx context.Context, tag string) error {
	if v.solomon == "" || !updater.IsNewerRelease(tag, lastWithoutKeeper) {
		fmt.Printf("%s cannot open the vault for development builds: not checked\n", tag)
		return nil
	}
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	keeper.Sources = []func(context.Context) (string, error){func(context.Context) (string, error) { return tag, nil }}
	if err := keeper.Prepare(ctx, home, nil); err != nil {
		return fmt.Errorf("prepare %s for development builds: %w", tag, err)
	}
	build, err := developmentBuild(ctx, tag)
	if err != nil {
		return err
	}
	release, stored := v.solomon, *v
	v.solomon = build
	if err := v.restartDaemon(ctx); err != nil {
		return fmt.Errorf("start the development build: %w", err)
	}
	if status, err := v.run(ctx, "server", "status"); err != nil || !strings.Contains(status, "-dev") {
		return fmt.Errorf("the development build does not run: %v\n%s", err, status)
	}
	if daemonLog() == "" {
		return errors.New("solomonh started a development build")
	}
	if err := v.check(ctx); err != nil {
		return fmt.Errorf("development build: %w", err)
	}
	v.provider, v.key, v.seeded = stored.provider+"Development", rand.Text(), false
	if err := v.check(ctx); err != nil {
		return fmt.Errorf("a key stored by the development build: %w", err)
	}
	if err := restartService(); err != nil {
		return fmt.Errorf("restart the service: %w", err)
	}
	if err := v.check(ctx); err != nil {
		return fmt.Errorf("development build after a service restart: %w", err)
	}
	v.solomon = release
	if err := v.restartDaemon(ctx); err != nil {
		return fmt.Errorf("return to %s: %w", tag, err)
	}
	if err := v.check(ctx); err != nil {
		return fmt.Errorf("%s after the development build: %w", tag, err)
	}
	v.provider, v.key = stored.provider, stored.key
	fmt.Printf("development build with %s: ok, with the vault\n", tag)
	return nil
}

func developmentBuild(ctx context.Context, tag string) (string, error) {
	if path := os.Getenv("SOLOMON_DEV_BIN"); path != "" {
		return path, nil
	}
	dir, err := os.MkdirTemp("", "helper-smoke-*")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "solomon")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	const module = "github.com/SAPPHIR3-ROS3/Solomon/v2026"
	command := exec.CommandContext(ctx, "go", "install",
		"-ldflags=-X "+module+"/internal/agent/commands.version="+tag+"-dev-smoke", module+"/cmd/solomon@"+tag)
	command.Env = append(os.Environ(), "GOBIN="+dir, "CGO_ENABLED=0")
	if output, err := command.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build a development Solomon: %w\n%s", err, output)
	}
	return path, nil
}

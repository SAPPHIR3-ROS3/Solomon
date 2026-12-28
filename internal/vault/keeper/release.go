package keeper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const Protocol = "solomon-vault-keeper/1"

const Command = "keeper"

var ErrNoRelease = errors.New("no published Solomon release can open the vault for this build yet")

const rejectedName = "unsupported"

func directory(home string) string { return filepath.Join(home, "vault-keeper") }

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "solomon.exe"
	}
	return "solomon"
}

func Cached(home string) (path, tag string) {
	entries, _ := os.ReadDir(directory(home))
	for _, entry := range entries {
		candidate := filepath.Join(directory(home), entry.Name(), binaryName())
		if !updater.IsReleaseTag(entry.Name()) || (tag != "" && !updater.IsNewerRelease(entry.Name(), tag)) {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			path, tag = candidate, entry.Name()
		}
	}
	return path, tag
}

var Sources = []func(context.Context) (string, error){
	func(ctx context.Context) (string, error) {
		tag, _, err := updater.CurrentSignedManifest(ctx)
		return tag, err
	},
	updater.LatestNightlyTag,
}

var Download = updater.DownloadReleaseCLI

func Prepare(ctx context.Context, home string, progress io.Writer) error {
	dir := directory(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, _ := os.ReadFile(filepath.Join(dir, rejectedName))
	rejected := strings.Fields(string(data))
	var failures []error
	for _, source := range Sources {
		tag, err := source(ctx)
		if err != nil {
			if !errors.Is(err, updater.ErrNoNightly) {
				failures = append(failures, err)
			}
			continue
		}
		if slices.Contains(rejected, tag) {
			continue
		}
		path := filepath.Join(dir, tag, binaryName())
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		supported, err := fetch(ctx, dir, tag, path, progress)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if supported {
			prune(dir, tag)
			return nil
		}
		rejected = append(rejected, tag)
		if err := os.WriteFile(filepath.Join(dir, rejectedName), []byte(strings.Join(rejected, "\n")+"\n"), 0o600); err != nil {
			return err
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("download a signed Solomon release for the vault: %w", errors.Join(failures...))
	}
	return ErrNoRelease
}

func fetch(ctx context.Context, dir, tag, path string, progress io.Writer) (bool, error) {
	stage, err := os.MkdirTemp(dir, ".stage-*")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(stage)
	staged := filepath.Join(stage, binaryName())
	if err := Download(ctx, tag, staged, progress); err != nil {
		return false, err
	}
	data, err := os.ReadFile(staged)
	if err != nil || !bytes.Contains(data, []byte(Protocol)) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	return true, os.Rename(staged, path)
}

func prune(dir, tag string) {
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if updater.IsReleaseTag(entry.Name()) && entry.Name() != tag {
			_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
}

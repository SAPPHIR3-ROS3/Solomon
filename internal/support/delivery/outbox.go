package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/gofrs/flock"
)

const (
	savedLimit    = 20
	savedLifetime = 30 * 24 * time.Hour
	sendingTime   = 2 * time.Minute
	flushInterval = 5 * time.Minute
)

func directories() []string {
	home, _ := paths.SolomonHome()
	var found []string
	if home != "" {
		found = append(found, filepath.Join(home, "reports"))
	}
	digest := sha256.Sum256([]byte(home))
	name := filepath.Join("solomon", "reports", hex.EncodeToString(digest[:6]))
	if cache, err := os.UserCacheDir(); err == nil {
		found = append(found, filepath.Join(cache, name))
	} else if current, err := user.Current(); err == nil && current.HomeDir != "" {
		found = append(found, filepath.Join(current.HomeDir, ".cache", name))
	}
	return found
}

func save(payload []byte) (string, error) {
	failure := errors.New("no folder is available")
	for _, directory := range directories() {
		path, err := saveIn(directory, payload)
		if err == nil {
			prune(directory)
			return path, nil
		}
		failure = err
	}
	return "", failure
}

func saveIn(directory string, payload []byte) (string, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(directory, time.Now().UTC().Format("20060102T150405")+"-*.tmp")
	if err != nil {
		return "", err
	}
	_, err = file.Write(payload)
	err = errors.Join(err, file.Close())
	path := strings.TrimSuffix(file.Name(), ".tmp") + ".json"
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return path, nil
}

func discard(path string) {
	if path == "" {
		return
	}
	_ = os.Remove(path)
	_ = os.Remove(filepath.Dir(path))
}

func saved(directory string) []string {
	files, _ := filepath.Glob(filepath.Join(directory, "*.json"))
	slices.Sort(files)
	return files
}

func prune(directory string) {
	files := saved(directory)
	for i, path := range files {
		info, err := os.Stat(path)
		if err == nil && (len(files)-i > savedLimit || time.Since(info.ModTime()) > savedLifetime) {
			_ = os.Remove(path)
		}
	}
}

func Flush(ctx context.Context) int {
	sent := 0
	for _, directory := range directories() {
		if len(saved(directory)) == 0 {
			continue
		}
		prune(directory)
		sent += flushDirectory(ctx, directory)
	}
	return sent
}

func flushDirectory(ctx context.Context, directory string) int {
	lock := flock.New(filepath.Join(directory, "sending.lock"))
	if locked, err := lock.TryLock(); err != nil || !locked {
		return 0
	}
	sent := 0
	defer func() {
		_ = lock.Close()
		if len(saved(directory)) == 0 {
			_ = os.Remove(lock.Path())
			_ = os.Remove(directory)
		}
	}()
	for _, path := range saved(directory) {
		info, err := os.Stat(path)
		if err != nil || time.Since(info.ModTime()) < sendingTime {
			continue
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if err := post(ctx, payload); err != nil {
			var rejected rejection
			if errors.As(err, &rejected) {
				continue
			}
			return sent
		}
		_ = os.Remove(path)
		sent++
	}
	return sent
}

func Run(ctx context.Context) {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		if sent := Flush(ctx); sent > 0 {
			logging.Diagnostic("saved support reports sent", map[string]any{"reports": sent})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

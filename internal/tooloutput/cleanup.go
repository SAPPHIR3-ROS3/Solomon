package tooloutput

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	SpillRetention = 30 * 24 * time.Hour
	pruneInterval  = 24 * time.Hour
)

var (
	pruneMu   sync.Mutex
	lastPrune time.Time
)

func PruneExpiredIfDue() {
	pruneMu.Lock()
	defer pruneMu.Unlock()
	now := time.Now()
	if !lastPrune.IsZero() && now.Sub(lastPrune) < pruneInterval {
		return
	}
	lastPrune = now
	if err := PruneExpired(now); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool spill prune failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
	}
}

func PruneExpired(now time.Time) error {
	projects, err := paths.ProjectsDir()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(projects)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var failures []error
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		failures = append(failures, removeSpills(entry.Name(), func(file os.DirEntry) bool {
			info, err := file.Info()
			return err == nil && now.Sub(info.ModTime()) > SpillRetention
		}))
	}
	return errors.Join(failures...)
}

func RemoveChatSpills(projectHex string, chatIDs []string) error {
	return removeSpills(projectHex, func(file os.DirEntry) bool {
		return spillBelongsTo(file.Name(), chatIDs)
	})
}

func removeSpills(projectHex string, match func(os.DirEntry) bool) error {
	dir, err := chatstore.TempDir(projectHex)
	if err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var failures []error
	for _, file := range files {
		if file.IsDir() || !match(file) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, file.Name())); err != nil && !os.IsNotExist(err) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

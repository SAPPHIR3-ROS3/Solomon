package guest

import (
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/tcppeer"
)

const cgroupRoot = "/sys/fs/cgroup"

// Docker, containerd, CRI-O and Podman end the name with the 64 digits of the
// container. The others are BuildKit, which uses slice:docker:id with systemd, Buildah,
// Kubernetes, LXC and machined.
var containerName = regexp.MustCompile(`^(?:.*[0-9a-f]{64}(?:\.scope)?|libpod[-_].*|buildkit|buildah.*|kubepods.*|lxc\.payload.*|machine\.slice|[^:]+\.slice:[^:]+:.+)$`)

var (
	ownContainer = sync.OnceValue(func() string {
		data, _ := os.ReadFile("/proc/self/cgroup")
		for line := range strings.Lines(string(data)) {
			if path, ok := strings.CutPrefix(strings.TrimSpace(line), "0::"); ok {
				return Container(path)
			}
		}
		return ""
	})
	cgroupAnswers sync.Map
)

// Container returns the part of a cgroup path that belongs to the innermost
// container, or "" outside containers.
func Container(path string) string {
	parts := strings.Split(path, "/")
	for index := len(parts) - 1; index >= 0; index-- {
		if containerName.MatchString(parts[index]) {
			return strings.Join(parts[:index+1], "/")
		}
	}
	return ""
}

// contained recognizes the containers that use the network of the host.
func contained(client, server netip.AddrPort) bool {
	id, err := tcppeer.Cgroup(client, server)
	if errors.Is(err, tcppeer.ErrClosed) {
		return anyContainer()
	}
	if err != nil {
		return false
	}
	if answer, ok := cgroupAnswers.Load(id); ok {
		return answer.(bool)
	}
	answer := false
	walkCgroups(func(path string, entry fs.DirEntry) bool {
		info, err := entry.Info()
		if err != nil {
			return true
		}
		if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Ino != id {
			return true
		}
		answer = foreign(path)
		cgroupAnswers.Store(id, answer)
		return false
	})
	return answer
}

func anyContainer() (found bool) {
	walkCgroups(func(path string, _ fs.DirEntry) bool {
		found = foreign(path)
		return !found
	})
	return found
}

func foreign(path string) bool {
	container := Container(path)
	return container != "" && container != ownContainer()
}

func walkCgroups(visit func(path string, entry fs.DirEntry) bool) {
	_ = filepath.WalkDir(cgroupRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() && !visit(strings.TrimPrefix(path, cgroupRoot), entry) {
			return filepath.SkipAll
		}
		return nil
	})
}

package guest

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/tcppeer"
)

type process struct {
	dir     string
	uid     uint32
	carrier bool
}

func carried(client, server netip.AddrPort) bool {
	if contained(client, server) {
		return true
	}
	processes, carriers := running()
	if !carriers {
		return false
	}
	socket, err := tcppeer.Find(client, server)
	if err != nil {
		return true
	}
	link := fmt.Sprintf("socket:[%d]", socket.Inode)
	hidden := false
	for _, process := range processes {
		if process.uid != socket.UID {
			continue
		}
		descriptors, err := os.ReadDir(filepath.Join(process.dir, "fd"))
		if err != nil {
			hidden = hidden || process.carrier
			continue
		}
		for _, descriptor := range descriptors {
			if target, err := os.Readlink(filepath.Join(process.dir, "fd", descriptor.Name())); err == nil && target == link {
				return process.carrier
			}
		}
	}
	// The files of processes of other users, and of programs that isolate
	// themselves such as pasta, cannot be read.
	return hidden
}

func running() (processes []process, carriers bool) {
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	for _, dir := range dirs {
		status, err := os.ReadFile(filepath.Join(dir, "status"))
		if err != nil {
			continue
		}
		var name string
		var uid uint64
		for line := range strings.Lines(string(status)) {
			key, value, _ := strings.Cut(line, ":")
			switch key {
			case "Name":
				name = strings.TrimSpace(value)
			case "Uid":
				if ids := strings.Fields(value); len(ids) > 3 {
					uid, _ = strconv.ParseUint(ids[3], 10, 32)
				}
			}
			if key == "Uid" {
				break
			}
		}
		program, _ := os.Readlink(filepath.Join(dir, "exe"))
		current := process{dir: dir, uid: uint32(uid), carrier: carrier(name) || carrier(filepath.Base(program))}
		carriers = carriers || current.carrier
		processes = append(processes, current)
	}
	return processes, carriers
}

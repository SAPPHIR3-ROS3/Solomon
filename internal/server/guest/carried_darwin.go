package guest

import (
	"net/netip"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/tcppeer"
	"golang.org/x/sys/unix"
)

func carried(client, server netip.AddrPort) bool {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return true
	}
	carriers := make(map[int]bool)
	for _, process := range processes {
		if carrier(unix.ByteSliceToString(process.Proc.P_comm[:])) {
			carriers[int(process.Proc.P_pid)] = true
		}
	}
	if len(carriers) == 0 {
		return false
	}
	socket, err := tcppeer.Find(client, server)
	return err != nil || carriers[socket.PID]
}

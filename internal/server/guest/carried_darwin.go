package guest

import (
	"net/netip"

	"golang.org/x/sys/unix"
	"solomon/internal/server/tcppeer"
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

package guest

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
	"solomon/internal/server/tcppeer"
)

func carried(client, server netip.AddrPort) bool {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(snapshot)
	carriers := make(map[int]bool)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if carrier(windows.UTF16ToString(entry.ExeFile[:])) {
			carriers[int(entry.ProcessID)] = true
		}
	}
	if len(carriers) == 0 {
		return false
	}
	socket, err := tcppeer.Find(client, server)
	return err != nil || carriers[socket.PID]
}

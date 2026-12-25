package isolation

import "golang.org/x/sys/unix"

func childProcesses() map[int][]int {
	children := map[int][]int{}
	processes, _ := unix.SysctlKinfoProcSlice("kern.proc.all")
	for _, process := range processes {
		parent := int(process.Eproc.Ppid)
		children[parent] = append(children[parent], int(process.Proc.P_pid))
	}
	return children
}

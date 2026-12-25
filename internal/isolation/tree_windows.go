package isolation

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func OwnTree(cmd *exec.Cmd) (func(), error) {
	return treeInJob(cmd, windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
}

func StopTree(cmd *exec.Cmd) (func(), error) {
	return treeInJob(cmd, windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK)
}

func treeInJob(cmd *exec.Cmd, flags uint32) (func(), error) {
	if _, owned := activations.Load(cmd); owned {
		return func() {}, nil
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = flags
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	stop := cmd.Cancel
	cmd.Cancel = func() error {
		err := stop()
		_ = windows.TerminateJobObject(job, 1)
		return err
	}
	activations.Store(cmd, func() error { return resumeInJob(cmd, job) })
	return sync.OnceFunc(func() {
		activations.Delete(cmd)
		_ = windows.CloseHandle(job)
	}), nil
}

func resumeInJob(cmd *exec.Cmd, job windows.Handle) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(cmd.Process.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		return err
	}
	status, _, _ := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess").Call(uintptr(process))
	if int32(status) < 0 {
		return windows.NTStatus(status)
	}
	return nil
}

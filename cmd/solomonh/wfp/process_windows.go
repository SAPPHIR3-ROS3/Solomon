//go:build windows

package wfp

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func openService(access uint32) (windows.Handle, error) {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, err
	}
	defer windows.CloseServiceHandle(manager)
	name, err := windows.UTF16PtrFromString(serviceName)
	if err != nil {
		return 0, err
	}
	return windows.OpenService(manager, name, access)
}

func serviceProcess() (uint32, error) {
	service, err := openService(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return 0, err
	}
	defer windows.CloseServiceHandle(service)
	var status windows.SERVICE_STATUS_PROCESS
	var needed uint32
	if err := windows.QueryServiceStatusEx(service, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&status)), uint32(unsafe.Sizeof(status)), &needed); err != nil {
		return 0, err
	}
	if status.CurrentState != windows.SERVICE_RUNNING || status.ProcessId == 0 {
		return 0, fmt.Errorf("the %s service is not running", serviceName)
	}
	return status.ProcessId, nil
}

func serviceBinary() (string, error) {
	service, err := openService(windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return "", err
	}
	defer windows.CloseServiceHandle(service)
	var needed uint32
	_ = windows.QueryServiceConfig(service, nil, 0, &needed)
	if needed == 0 {
		return "", fmt.Errorf("query %s configuration", serviceName)
	}
	buffer := make([]byte, needed)
	config := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buffer[0]))
	if err := windows.QueryServiceConfig(service, config, needed, &needed); err != nil {
		return "", err
	}
	return windows.UTF16PtrToString(config.BinaryPathName), nil
}

func openPipe() (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(pipeName())
	if err != nil {
		return 0, err
	}
	deadline := time.Now().Add(pipeBusyWait)
	for {
		h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.FILE_WRITE_DATA, 0, nil, windows.OPEN_EXISTING, 0, 0)
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || time.Now().After(deadline) {
			return h, err
		}
		time.Sleep(pipeBusyRetry)
	}
}

const (
	pipeBusyWait  = 5 * time.Second
	pipeBusyRetry = 10 * time.Millisecond
)

func pipeServer(h windows.Handle) (uint32, error) {
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(h, &pid); err != nil {
		return 0, err
	}
	return pid, nil
}

func verifyServer(h windows.Handle) error {
	if pipeName() != defaultPipe {
		return nil
	}
	server, err := pipeServer(h)
	if err != nil {
		return err
	}
	service, err := serviceProcess()
	if err != nil {
		return err
	}
	if server != service {
		return fmt.Errorf("%s is served by process %d instead of the %s service", defaultPipe, server, serviceName)
	}
	return nil
}

func binaryCommand(exe string) string {
	return windows.EscapeArg(exe) + " wfp-service"
}

func Ready(exe string) error {
	binary, err := serviceBinary()
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.ReplaceAll(binary, `"`, ""), strings.ReplaceAll(binaryCommand(exe), `"`, "")) {
		return fmt.Errorf("the %s service runs %s instead of %s", serviceName, binary, exe)
	}
	h, err := openPipe()
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return verifyServer(h)
}

func processImage(pid uint32) (windows.Handle, string, error) {
	process, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return 0, "", err
	}
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		_ = windows.CloseHandle(process)
		return 0, "", err
	}
	return process, filepath.Base(windows.UTF16ToString(buffer[:size])), nil
}

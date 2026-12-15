//go:build windows

package wfp

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceTimeout = 30 * time.Second

func Install(exe string) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if err == nil {
		err = reconfigure(service, exe)
	} else {
		service, err = manager.CreateService(serviceName, exe, mgr.Config{StartType: mgr.StartAutomatic, DisplayName: "Solomon WFP"}, "wfp-service")
	}
	if err != nil {
		return err
	}
	defer service.Close()
	if err := stopStaleServer(); err != nil {
		return err
	}
	if err := service.Start(); err != nil {
		return fmt.Errorf("start %s: %w", serviceName, err)
	}
	return waitReady(exe)
}

func reconfigure(service *mgr.Service, exe string) error {
	if err := stop(service); err != nil {
		service.Close()
		return err
	}
	config, err := service.Config()
	if err != nil {
		service.Close()
		return err
	}
	config.BinaryPathName = binaryCommand(exe)
	config.StartType = mgr.StartAutomatic
	if err := service.UpdateConfig(config); err != nil {
		service.Close()
		return err
	}
	return nil
}

func stop(service *mgr.Service) error {
	status, err := service.Control(svc.Stop)
	if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stop %s: %w", serviceName, err)
	}
	deadline := time.Now().Add(serviceTimeout)
	for status.State != svc.Stopped {
		if time.Now().After(deadline) {
			return fmt.Errorf("%s did not stop", serviceName)
		}
		time.Sleep(200 * time.Millisecond)
		if status, err = service.Query(); err != nil {
			return err
		}
	}
	return nil
}

func stopStaleServer() error {
	h, err := openPipe()
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect %s: %w", defaultPipe, err)
	}
	pid, err := pipeServer(h)
	_ = windows.CloseHandle(h)
	if err != nil {
		return err
	}
	process, image, err := processImage(pid)
	if err != nil {
		return fmt.Errorf("inspect process %d serving %s: %w", pid, defaultPipe, err)
	}
	defer windows.CloseHandle(process)
	if !strings.EqualFold(image, "solomonh.exe") {
		return fmt.Errorf("%s is held by %s (process %d)", defaultPipe, image, pid)
	}
	if err := windows.TerminateProcess(process, 1); err != nil {
		return fmt.Errorf("stop stale solomonh process %d: %w", pid, err)
	}
	_, err = windows.WaitForSingleObject(process, uint32(serviceTimeout.Milliseconds()))
	return err
}

func waitReady(exe string) error {
	deadline := time.Now().Add(serviceTimeout)
	for {
		err := Ready(exe)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s is not ready: %w", serviceName, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func Restart(exe string) error {
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(serviceName)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer service.Close()
	if err := stop(service); err != nil {
		return err
	}
	if err := stopStaleServer(); err != nil {
		return err
	}
	if err := service.Start(); err != nil {
		return fmt.Errorf("start %s: %w", serviceName, err)
	}
	return waitReady(exe)
}

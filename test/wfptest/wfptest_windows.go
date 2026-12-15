//go:build windows

package wfptest

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/wfp"
	"golang.org/x/sys/windows"
)

const PipeEnv = "SOLOMON_WFP_PIPE"

func Available() bool {
	return agentpermissions.IsAdministrator()
}

func Start(ctx context.Context) error {
	pipe := `\\.\pipe\solomon-wfp-test-` + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := os.Setenv(PipeEnv, pipe); err != nil {
		return err
	}
	service := make(chan error, 1)
	go func() { service <- wfp.RunService(ctx) }()
	name, err := windows.UTF16PtrFromString(pipe)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-service:
			return fmt.Errorf("WFP service stopped: %w", err)
		default:
		}
		if handle, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0); err == nil {
			_ = windows.CloseHandle(handle)
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("WFP service did not start")
}

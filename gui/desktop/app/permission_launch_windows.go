package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	window     windows.Handle
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   windows.Handle
	idList     uintptr
	class      *uint16
	classKey   windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

func launchPermissionHelper(ctx context.Context, path string, args []string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	parameters, err := windows.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return err
	}
	directory, err := windows.UTF16PtrFromString(filepath.Dir(path))
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	info := shellExecuteInfo{mask: 0x40, verb: verb, file: file, parameters: parameters, directory: directory}
	info.size = uint32(unsafe.Sizeof(info))
	shellExecute := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	ok, _, callErr := shellExecute.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return fmt.Errorf("system authorization did not complete: %w", callErr)
	}
	if info.process == 0 {
		return fmt.Errorf("the system did not return a handle for solomonh")
	}
	defer windows.CloseHandle(info.process)
	for {
		status, err := windows.WaitForSingleObject(info.process, 100)
		if err != nil {
			return err
		}
		if status == windows.WAIT_OBJECT_0 {
			var code uint32
			if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
				return err
			}
			if code != 0 {
				return fmt.Errorf("solomonh did not apply the permission change (exit %d)", code)
			}
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

package main

import (
	"os/exec"
	"syscall"

	"solomon/internal/childproc"
)

func configureDesktopProcess(cmd *exec.Cmd) {
	// Keep the GUI independent of the CLI without hiding its native window.
	childproc.SetAttributes(cmd, syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP})
}

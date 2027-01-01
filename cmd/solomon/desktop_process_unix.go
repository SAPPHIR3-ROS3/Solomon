//go:build !windows

package main

import (
	"os/exec"

	"solomon/cmd/solomon/server/detach"
)

func configureDesktopProcess(cmd *exec.Cmd) {
	detach.Configure(cmd)
}

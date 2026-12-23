//go:build !windows

package childproc

import "os/exec"

func prepare(cmd *exec.Cmd) *exec.Cmd { return cmd }

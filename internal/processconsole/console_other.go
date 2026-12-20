//go:build !windows

package processconsole

import "os/exec"

func ConfigureBackground(cmd *exec.Cmd) {}

package desktopgit

import (
	"errors"
	"os/exec"
)

var ErrGitMissing = errors.New("Git executable not found in PATH")

func RequireGit() error {
	if _, err := exec.LookPath("git"); err != nil {
		return ErrGitMissing
	}
	return nil
}

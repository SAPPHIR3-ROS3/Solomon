// Package childproc starts the child processes of Solomon.
//
// On Windows the daemon solomonh starts runs at an integrity level above the
// other processes of the user, which closes it to them. Children would inherit
// that level: they would be closed to the user's debuggers and task managers, and
// could reach into the daemon. solomonh therefore also hands the daemon an
// ordinary token, which this package gives to every child. Everywhere else it is
// plain os/exec.
//
// On Linux solomonh runs the daemon from a copy nobody may read, which closes
// its memory; Executable names the readable copy for its children.
//
// Code that can run in the daemon must start processes through this package.
package childproc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// HardenedDir is the directory, inside that of a protected daemon copy, that
// holds the image the daemon itself runs from.
const HardenedDir = "hardened"

// Executable is os.Executable for starting this program again as a child.
func Executable() (string, error) {
	path, err := os.Executable()
	return Readable(path), err
}

// Readable returns the copy of the daemon image path that children run, or path
// itself when there is none.
func Readable(path string) string {
	if filepath.Base(filepath.Dir(path)) != HardenedDir {
		return path
	}
	readable := filepath.Join(filepath.Dir(filepath.Dir(path)), filepath.Base(path))
	if _, err := os.Stat(readable); err != nil {
		return path
	}
	return readable
}

// Command is exec.Command for a child with the ordinary token.
func Command(name string, args ...string) *exec.Cmd {
	return prepare(exec.Command(name, args...))
}

// CommandContext is exec.CommandContext for a child with the ordinary token.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return prepare(exec.CommandContext(ctx, name, args...))
}

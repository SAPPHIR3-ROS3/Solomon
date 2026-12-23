// Package childproc starts the child processes of Solomon.
//
// On Windows the daemon solomonh starts runs at an integrity level above the
// other processes of the user, which closes it to them. Children would inherit
// that level: they would be closed to the user's debuggers and task managers, and
// could reach into the daemon. solomonh therefore also hands the daemon an
// ordinary token, which this package gives to every child. Everywhere else it is
// plain os/exec.
//
// Code that can run in the daemon must start processes through this package.
package childproc

import (
	"context"
	"os/exec"
)

// Command is exec.Command for a child with the ordinary token.
func Command(name string, args ...string) *exec.Cmd {
	return prepare(exec.Command(name, args...))
}

// CommandContext is exec.CommandContext for a child with the ordinary token.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return prepare(exec.CommandContext(ctx, name, args...))
}

package app

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func launchPermissionHelper(ctx context.Context, path string, args []string) error {
	const script = `on run arguments
	set shellCommand to ""
	repeat with argument in arguments
		set shellCommand to shellCommand & " " & quoted form of (argument as text)
	end repeat
	do shell script shellCommand with administrator privileges
end run`
	commandArgs := append([]string{"-e", script, "--", path}, args...)
	output, err := exec.CommandContext(ctx, "/usr/bin/osascript", commandArgs...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("system authorization did not complete: %w %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

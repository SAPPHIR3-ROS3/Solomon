package agentpermissions

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func Elevate(ctx context.Context, path string, args []string) error {
	output, err := exec.CommandContext(ctx, "/usr/bin/pkexec", append([]string{"--disable-internal-agent", path}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("system authorization did not complete: %w %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

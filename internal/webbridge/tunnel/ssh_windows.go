package tunnel

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

func shim(dir, executable, tool string) (string, string, os.FileMode) {
	content := "@\"" + executable + "\" web-ssh " + tool + " %*\r\n@exit /b %ERRORLEVEL%\r\n"
	return filepath.Join(dir, tool+".cmd"), content, 0o644
}

func proxyCommand(executable string) string {
	return "\"" + strings.ReplaceAll(executable, `\`, `/`) + "\" web-connect %h %p"
}

func executableMode(os.FileInfo) bool {
	return true
}

func fallbackConfig([]string) string {
	return ""
}

func execTool(path string, argv []string) int {
	cmd := childproc.Command(path, argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func GitSSHCommand(_, executable string) string {
	return "ssh -o ProxyCommand=\"" + strings.ReplaceAll(executable, `\`, `/`) + " web-connect %h %p\""
}

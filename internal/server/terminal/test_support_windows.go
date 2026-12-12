//go:build windows

package terminal

// StartTerminalProcessForTest exercises ConPTY with redirected host handles.
func StartTerminalProcessForTest(shell string, args []string, cwd string) (terminalProcess, error) {
	return startTerminalProcess(terminalProcessOptions{
		Shell: shell, Args: args, Cwd: cwd, Cols: 80, Rows: 24,
	})
}

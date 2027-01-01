package agentruntime

import (
	"context"
	"os"
	"path/filepath"
	"solomon/internal/logging"
	"time"

	"solomon/internal/agent/runtime/multiline"
	"solomon/internal/agent/runtime/repl/shellhist"
	"solomon/internal/agent/tools"
	"solomon/internal/tooling"
)

func (r *Runtime) releaseTTYForSubprocess() func() {
	if r.RL == nil {
		return func() {}
	}
	r.RL.Clean()
	_ = r.RL.Terminal.ExitRawMode()
	multiline.WriteTerminalModeSequences(multiline.BracketedPasteDisable + multiline.MouseReportDisable)
	restoreConsole := multiline.PrepareConsoleInput()
	return func() {
		restoreConsole()
		multiline.WriteTerminalModeSequences(multiline.BracketedPasteEnable)
		multiline.EnsureCookedTTY()
		r.RL.Refresh()
	}
}

func (r *Runtime) runUserShellLine(ctx context.Context, script string) error {
	wd := r.ProjRoot
	if p, err := filepath.Abs(r.ProjRoot); err == nil {
		wd = p
	}
	c := tools.NewShellCommand(ctx, wd, script)
	c.Stdout = r.Out
	c.Stderr = r.Out
	c.Stdin = os.Stdin
	release := r.releaseTTYForSubprocess()
	defer release()
	_, err := tools.WithShellChangeTracking(ctx, r.toolEnv(tooling.Invocation{}), script, func() (any, error) {
		started := time.Now()
		err := c.Run()
		logging.ProcessFinished(ctx, c, "user.shell", started, err)
		return nil, err
	})
	if err != nil {
		return err
	}
	if err := r.persistSession(); err != nil {
		return err
	}
	_ = shellhist.Append(script)
	return nil
}

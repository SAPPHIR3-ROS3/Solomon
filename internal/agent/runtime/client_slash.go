package agentruntime

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/btw"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

func (r *Runtime) RunClientSlash(ctx context.Context, line string, readLine func(string) (string, error)) error {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return nil
	}
	name := strings.ToLower(strings.TrimPrefix(parts[0], "/"))
	if !commands.ClientSlashAvailable(name) {
		return fmt.Errorf("/%s is managed by the client or by the Solomon terminal", name)
	}
	return r.dispatchDetachedSlash(ctx, line, readLine)
}

func (r *Runtime) dispatchDetachedSlash(ctx context.Context, line string, readLine func(string) (string, error)) error {
	if err := r.waitProviderReady(ctx); err != nil {
		return err
	}
	d := r.slashDeps(ctx)
	d.Stdin = strings.NewReader("")
	d.ReadLine = readLine
	d.ReadSecret = nil
	d.AnswerSecret = nil
	d.PrefillInput = nil
	d.PrintWelcomeBanner = nil
	return slash.Dispatch(d, line)
}

func (r *Runtime) AskSideQuestion(ctx context.Context, question string, out, reasoning io.Writer) error {
	if err := r.waitProviderReady(ctx); err != nil {
		return err
	}
	usage, err := btw.Ask(ctx, turnHost{r}, question, out, reasoning)
	if err != nil {
		return err
	}
	r.noteUsage(usage, false)
	return nil
}

func (r *Runtime) saveSettings() error {
	if r.SaveSettings != nil {
		return r.SaveSettings(r.Cfg)
	}
	return config.Save(r.Cfg)
}

func (r *Runtime) noteUsage(usage llm.UsageStats, main bool) {
	if r.OnUsage != nil {
		r.OnUsage(usage, main)
	}
}

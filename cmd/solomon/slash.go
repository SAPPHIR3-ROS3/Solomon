package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/replcomplete"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

var terminalSequence = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

type commandOutput struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *commandOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(p)
}

func (o *commandOutput) take() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	text := terminalSequence.ReplaceAllString(o.buf.String(), "")
	o.buf.Reset()
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimRight(line, " \t\r"); line != "===SYSTEM===" {
			lines = append(lines, line)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

type chunkWriter struct {
	emit func(acp.Update)
	kind string
}

func (w chunkWriter) Write(p []byte) (int, error) {
	if text := terminalSequence.ReplaceAllString(string(p), ""); text != "" {
		w.emit(textUpdate(w.kind, text))
	}
	return len(p), nil
}

func textUpdate(kind, text string) acp.Update {
	return acp.Update{"sessionUpdate": kind, "content": map[string]any{"type": "text", "text": text}}
}

func (r *acpRunner) Commands() []any {
	descriptions := commands.SlashBuiltinDescriptions(r.runtime.Cfg)
	descriptions["models"] = "/models | /models <provider/model> — list models or switch the model of this session"
	descriptions["btw"] = "/btw <question> — ask a side question without adding it to the conversation"
	result := []any{}
	for _, name := range replcomplete.SlashCommandNames(replcomplete.ReplCompleteEnv{Cfg: r.runtime.Cfg, ProjHex: r.runtime.ProjHex, ProjRoot: r.runtime.ProjRoot}) {
		if !commands.ClientSlashAvailable(name) {
			continue
		}
		detail, builtin := descriptions[name]
		if !builtin {
			result = append(result, map[string]any{"name": name, "description": "Run installed skill", "input": map[string]any{"hint": "request"}})
			continue
		}
		command := map[string]any{"name": name, "description": detail}
		if _, usage, ok := strings.Cut(strings.SplitN(detail, " — ", 2)[0], "/"+name+" "); ok {
			command["input"] = map[string]any{"hint": strings.TrimSpace(usage)}
		}
		result = append(result, command)
	}
	return result
}

func (r *acpRunner) runCommand(ctx context.Context, line string) error {
	name, argument, _ := strings.Cut(strings.TrimSpace(line), " ")
	name, argument = strings.ToLower(strings.TrimPrefix(name, "/")), strings.TrimSpace(argument)
	mode, runtimeOut := r.runtime.Mode, r.runtime.Out
	out := &commandOutput{}
	r.runtime.Out = out
	defer func() { r.runtime.Out = runtimeOut }()
	before := *r.runtime.Cfg
	r.runtime.SaveSettings = func(after *config.Root) error { return r.saveSettings(ctx, before, after) }
	defer func() { r.runtime.SaveSettings = nil }()

	var err error
	switch name {
	case "help":
		r.writeHelp(out)
	case "models":
		err = r.runModels(ctx, out, argument)
	case "btw":
		err = r.runtime.AskSideQuestion(ctx, argument, chunkWriter{r.emit, "agent_message_chunk"}, chunkWriter{r.emit, "agent_thought_chunk"})
	default:
		err = r.runtime.RunClientSlash(ctx, line, r.confirm(ctx, out))
	}
	text := out.take()
	if err == nil && (name == "compact" || name == "summarize") {
		text = "Conversation compacted."
	}
	var failure *cievents.RunError
	if err != nil && (ctx.Err() != nil || errors.As(err, &failure)) {
		return err
	}
	if err != nil {
		text = strings.TrimSpace(text + "\n" + err.Error())
	}
	if text != "" {
		r.emit(textUpdate("agent_message_chunk", text))
	}
	if name == "agent" || name == "chat" {
		if mode != r.runtime.Mode {
			id := "code"
			if r.runtime.Mode == "chat" {
				id = "chat"
			}
			r.emit(acp.Update{"sessionUpdate": "current_mode_update", "currentModeId": id})
		}
	}
	r.applyAccess()
	r.emitPlan()
	r.emit(acp.Update{"sessionUpdate": "config_option_update", "configOptions": r.Configuration()["configOptions"]})
	r.emit(acp.Update{"sessionUpdate": "available_commands_update", "availableCommands": r.Commands()})
	return nil
}

func (r *acpRunner) writeHelp(out io.Writer) {
	for _, item := range r.Commands() {
		command := item.(map[string]any)
		fmt.Fprintf(out, "- `/%s`: %s\n", command["name"], command["description"])
	}
}

func (r *acpRunner) runModels(ctx context.Context, out io.Writer, target string) error {
	if target != "" {
		if err := r.Configure(ctx, "model", target); err != nil {
			return err
		}
		fmt.Fprintf(out, "Model: %s/%s", r.runtime.Prov.Name, r.runtime.Model)
		return nil
	}
	models := r.Configuration()["models"].(map[string]any)
	for _, item := range models["availableModels"].([]any) {
		id := item.(map[string]any)["modelId"]
		marker := ""
		if id == models["currentModelId"] {
			marker = " (current)"
		}
		fmt.Fprintf(out, "- %s%s\n", id, marker)
	}
	return nil
}

func (r *acpRunner) confirm(ctx context.Context, out *commandOutput) func(string) (string, error) {
	return func(prompt string) (string, error) {
		if !strings.Contains(prompt, "[y/N]") {
			return "", fmt.Errorf("this command requires interactive input; run it in the Solomon terminal")
		}
		if text := out.take(); text != "" {
			r.emit(textUpdate("agent_message_chunk", text))
		}
		title := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(prompt), "[y/N]:"))
		action, err := acp.RequestPermission(ctx, acp.Update{"toolCallId": "confirm-" + rand.Text(), "title": title, "kind": "other", "status": "pending"},
			[]acp.PermissionOption{{ID: "yes", Name: "Confirm", Kind: "allow_once"}, {ID: "no", Name: "Cancel", Kind: "reject_once"}})
		return action, err
	}
}

func (r *acpRunner) saveSettings(ctx context.Context, before config.Root, after *config.Root) error {
	err := func() error {
		if before.EffectiveFastMode() != after.EffectiveFastMode() {
			value := "off"
			if after.EffectiveFastMode() {
				value = "on"
			}
			if err := r.Configure(ctx, "fast", value); err != nil {
				return err
			}
		}
		if before.ReasoningEffort != after.ReasoningEffort {
			if err := r.Configure(ctx, "reasoning", after.ReasoningEffort); err != nil {
				return err
			}
		}
		return config.SaveChanges(&before, after)
	}()
	if err != nil {
		*after = before
		config.RememberCurrentModelMode(after)
	}
	return err
}

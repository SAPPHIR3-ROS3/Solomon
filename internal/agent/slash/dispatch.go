package slash

import (
	"errors"
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/skills"
)

var ErrExitChat = errors.New("exit chat")

var ErrRestartSolomon = errors.New("restart solomon")

// IsCommand distinguishes a slash command from an absolute filesystem path.
// Only the first token is inspected: command arguments may contain paths.
func IsCommand(line string) bool {
	fields := strings.Fields(line)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return false
	}
	name := strings.TrimPrefix(fields[0], "/")
	return name != "" && !strings.ContainsAny(name, "/\\")
}

func splitSlashArgs(line string) []string {
	line = strings.TrimSpace(line)
	if i := strings.IndexAny(line, " \t"); i >= 0 && slashCommandName([]string{line[:i]}) == "worktrees" {
		return []string{line[:i], strings.TrimSpace(line[i:])}
	}
	var fields []string
	for len(line) > 0 {
		if line[0] == '"' {
			line = line[1:]
			var b strings.Builder
			for len(line) > 0 {
				if line[0] == '\\' && len(line) > 1 {
					b.WriteByte(line[1])
					line = line[2:]
					continue
				}
				if line[0] == '"' {
					line = line[1:]
					break
				}
				b.WriteByte(line[0])
				line = line[1:]
			}
			fields = append(fields, b.String())
			line = strings.TrimLeft(line, " \t")
			continue
		}
		i := strings.IndexAny(line, " \t")
		if i < 0 {
			fields = append(fields, line)
			break
		}
		fields = append(fields, line[:i])
		line = strings.TrimLeft(line[i:], " \t")
	}
	return fields
}

func slashCommandName(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	t := strings.TrimSpace(parts[0])
	t = strings.TrimPrefix(t, "/")
	t = strings.TrimSpace(t)
	t = strings.Trim(t, "\ufeff\u200b\u200c\u200d")
	return strings.ToLower(t)
}

// RunsSkill reports whether line invokes a skill, which starts an agent turn instead of printing output.
func RunsSkill(line, projHex, projRoot string) bool {
	if !IsCommand(line) {
		return false
	}
	name := slashCommandName(splitSlashArgs(line))
	if strings.HasPrefix(name, "skill:") {
		return true
	}
	if name == "" || name == "docs" {
		return false
	}
	if _, reserved := skills.ReservedSlashCommandNames()[name]; reserved {
		return false
	}
	e, err := skills.LookupSkillBySlashCommand(name, projHex, projRoot)
	return err == nil && e != nil
}

func Dispatch(d commands.Deps, line string) error {
	parts := splitSlashArgs(line)
	if len(parts) == 0 {
		return nil
	}
	name := slashCommandName(parts)
	if name != "" {
		logging.Log(logging.INFO_LOG_LEVEL, "slash dispatch", logging.LogOptions{Params: map[string]any{"command": name}})
	}
	if name == "docs" {
		if err := commands.RunDocsSlash(d, strings.TrimSpace(line)); err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "docs command failed", logging.LogOptions{Params: map[string]any{"command": name, "err": err.Error()}})
			return err
		}
		return nil
	}
	if strings.HasPrefix(name, "skill:") {
		if err := commands.RunForcedSkillSlash(d, strings.TrimSpace(line)); err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "forced skill command failed", logging.LogOptions{Params: map[string]any{"command": name, "err": err.Error()}})
			return err
		}
		return nil
	}
	ok, err := commands.DispatchBuiltinSlash(d, parts, name)
	if ok {
		if errors.Is(err, commands.ErrBuiltinExitChat) {
			return ErrExitChat
		}
		if errors.Is(err, commands.ErrRestartSolomon) {
			return ErrRestartSolomon
		}
		if err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "slash command failed", logging.LogOptions{Params: map[string]any{"command": name, "err": err.Error()}})
		}
		return err
	}
	e, skillErr := skills.LookupSkillBySlashCommand(name, d.ProjHex, d.ProjRoot)
	if skillErr != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "slash skill lookup failed", logging.LogOptions{Params: map[string]any{"command": name, "err": skillErr.Error()}})
		return skillErr
	}
	if e != nil {
		if err := commands.RunSkillSlash(d, *e, line); err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "slash skill command failed", logging.LogOptions{Params: map[string]any{"command": name, "skill": e.Name, "err": err.Error()}})
			return err
		}
		return nil
	}
	err = fmt.Errorf("unknown command /%s (try /help)", name)
	logging.Log(logging.WARNING_LOG_LEVEL, "unknown slash command", logging.LogOptions{Params: map[string]any{"command": name}})
	return err
}

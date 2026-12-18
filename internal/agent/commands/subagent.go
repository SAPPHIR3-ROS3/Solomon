package commands

import (
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

func Subagent(d Deps, parts []string) error {
	if len(parts) < 2 {
		return Agents(d)
	}
	sub := strings.ToLower(parts[1])
	switch sub {
	case "resume", "stop", "cancel":
		if len(parts) < 3 {
			return fmt.Errorf("usage: /agents %s <id|title>", sub)
		}
		return subagentCommand(d, sub, strings.Join(parts[2:], " "))
	default:
		return subagentCommand(d, sub, strings.Join(parts[2:], " "))
	}
}

func padRight(s string, w int) string {
	if len(s) >= w {
		return s
	}
	return s + strings.Repeat(" ", w-len(s))
}

func subagentCommand(d Deps, cmd, target string) error {
	sessions, err := chatstore.ListSubSessions(d.ProjHex)
	if err != nil {
		return err
	}
	var sess *chatstore.SubSession
	target = strings.TrimSpace(target)
	for _, s := range sessions {
		if s.ID == target || strings.EqualFold(s.Title, target) {
			sess = s
			break
		}
	}
	if sess == nil {
		return fmt.Errorf("subagent not found: %s", target)
	}
	switch cmd {
	case "stop":
		if d.ControlSubagent != nil {
			return d.ControlSubagent(sess.ID, cmd)
		}
		sess.Status = chatstore.SubStatusPaused
		return chatstore.WriteSubSession(sess.ProjectHex, sess)
	case "cancel":
		if d.ControlSubagent != nil {
			return d.ControlSubagent(sess.ID, cmd)
		}
		sess.Status = chatstore.SubStatusCancelled
		return chatstore.WriteSubSession(sess.ProjectHex, sess)
	case "resume":
		if d.ControlSubagent != nil {
			return d.ControlSubagent(sess.ID, cmd)
		}
		if chatstore.SubSessionRunning(sess.Status) {
			return fmt.Errorf("subagent %s is running; stop first", sess.ID)
		}
		sess.Status = chatstore.SubStatusRunning
		if err := chatstore.WriteSubSession(sess.ProjectHex, sess); err != nil {
			return err
		}
		PrintSystemf(d.Out, "subagent %s marked running; use tool resume=%s to continue", sess.Title, sess.ID)
		return nil
	default:
		return fmt.Errorf("unknown /agents command: %s", cmd)
	}
}

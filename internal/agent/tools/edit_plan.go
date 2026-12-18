package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
)

func signatureEditPlan(name, oldStr, newStr string) {}

type editPlanArgs struct {
	Name   string `json:"name"`
	Old    string `json:"old"`
	New    string `json:"new"`
	Intent string `json:"intent"`
}

var editPlanDump = toolDump{"editPlan", "Replace first occurrence of old segment in plan file. Requires intent (brief purpose).", signatureEditPlan}

func execEditPlan(env *Env, raw json.RawMessage) (any, error) {
	var a editPlanArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	if strings.TrimSpace(a.Intent) == "" {
		return nil, fmt.Errorf("intent must be a non-empty brief phrase")
	}
	fn, err := project.NormalizePlanName(a.Name)
	if err != nil {
		return nil, err
	}
	dir, err := chatPlansDir(env.ProjHex)
	if err != nil {
		return nil, err
	}
	p := filepath.Join(dir, fn)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	s := string(b)
	if !strings.Contains(s, a.Old) {
		return map[string]any{"ok": false, "reason": "old not found"}, nil
	}
	s = strings.Replace(s, a.Old, a.New, 1)
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "path": p, "intent": a.Intent}, nil
}

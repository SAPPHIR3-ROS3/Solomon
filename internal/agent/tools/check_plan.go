package tools

import (
	"encoding/json"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/plan"
)

func signatureCheckPlan(name string, full bool) {}

type checkPlanArgs struct {
	Name string `json:"name"`
	Full *bool  `json:"full"`
}

var checkPlanDump = toolDump{"checkPlan", "Inspect plan status and remaining todos, or return full plan body.", signatureCheckPlan}

var deletePlanDump = toolDump{"deletePlan", "Delete a plan file from the project plans directory.", signatureDeletePlan}

func signatureDeletePlan(name string) {}

func execCheckPlan(env *Env, raw json.RawMessage) (any, error) {
	var a checkPlanArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	p, err := planPath(env, a.Name)
	if err != nil {
		return nil, err
	}
	meta, sec, b, err := plan.ReadFile(p)
	if err != nil {
		return nil, err
	}
	full := a.Full != nil && *a.Full
	if full {
		_, body, err := plan.ParseDocument(b)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":     true,
			"path":   p,
			"status": meta.Status,
			"body":   string(body),
		}, nil
	}
	open := plan.OpenTodos(sec.Todo.Checklist)
	var remaining []map[string]string
	for _, it := range open {
		remaining = append(remaining, map[string]string{"sha": it.SHA, "todo": it.Text})
	}
	return map[string]any{
		"ok":              true,
		"path":            p,
		"status":          meta.Status,
		"remaining_todos": remaining,
	}, nil
}

func execDeletePlan(env *Env, raw json.RawMessage) (any, error) {
	var a checkPlanArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	p, err := planPath(env, a.Name)
	if err != nil {
		return nil, err
	}
	fn, _ := resolvePlanName(env, a.Name)
	if err := os.Remove(p); err != nil {
		return nil, err
	}
	if env.ActivePlanName != nil && env.ActivePlanName() == fn {
		if env.SetPlanningActive != nil {
			env.SetPlanningActive("")
		}
		if env.SetPlanImplementing != nil {
			env.SetPlanImplementing(false)
		}
	}
	return map[string]any{"ok": true, "path": p}, nil
}

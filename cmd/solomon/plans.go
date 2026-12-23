package main

import (
	"errors"
	"os"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/plan"
)

type planView struct {
	name  string
	items []plan.TodoItem
}

func (r *acpRunner) emitPlan() {
	if r.emit == nil || r.runtime.Session == nil {
		return
	}
	name := r.runtime.Session.ActivePlanName
	if name == "" {
		name = r.plan.name
	}
	if name == "" {
		return
	}
	dir, err := chatstore.PlansDir(r.runtime.ProjHex)
	if err != nil {
		return
	}
	path, err := plan.ResolvePath(dir, name)
	if err != nil {
		return
	}
	_, sections, _, err := plan.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && name == r.plan.name {
		r.plan = planView{}
		r.emit(acp.Update{"sessionUpdate": "plan_removed", "planId": name})
		return
	}
	items := sections.Todo.Checklist
	if err != nil || (name == r.plan.name && slices.Equal(items, r.plan.items)) || (name != r.plan.name && len(items) == 0) {
		return
	}
	r.plan = planView{name: name, items: items}
	entries := make([]any, 0, len(items))
	for _, item := range items {
		status := "pending"
		if item.Checked {
			status = "completed"
		}
		entries = append(entries, map[string]any{"content": item.Text, "priority": "medium", "status": status})
	}
	r.emit(acp.Update{"sessionUpdate": "plan_update", "plan": map[string]any{"type": "items", "planId": name, "entries": entries}})
}

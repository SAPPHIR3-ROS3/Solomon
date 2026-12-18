package tools

import (
	"encoding/json"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/plan"
)

func signatureCreatePlan(name, goal string) {}

type createPlanArgs struct {
	Name string `json:"name"`
	Goal string `json:"goal"`
}

var createPlanDump = toolDump{"createPlan", "Create a structured plan file with frontmatter and Goal section under the project plans directory.", signatureCreatePlan}

func execCreatePlan(env *Env, raw json.RawMessage) (any, error) {
	var a createPlanArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	fn, err := resolvePlanName(env, a.Name)
	if err != nil {
		return nil, err
	}
	dir, err := chatPlansDir(env.ProjHex)
	if err != nil {
		return nil, err
	}
	p, err := plan.ResolvePath(dir, fn)
	if err != nil {
		return nil, err
	}
	git := plan.GitMetaFromRoot(env.ProjRoot)
	meta := plan.NewMeta(git, plan.StatusNotBuilt)
	body := plan.SkeletonBody(a.Goal)
	doc, err := plan.WriteDocument(meta, body)
	if err != nil {
		return nil, err
	}
	if err := writePlanBytes(p, doc); err != nil {
		return nil, err
	}
	pending, _ := plan.CountPending(dir)
	activatePlan(env, fn)
	return map[string]any{"ok": true, "path": p, "pending_plans": pending}, nil
}

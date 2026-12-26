package server

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
)

func showScriptRun(tool *apiToolCall, args map[string]any, runActive bool) {
	background := args["run_in_background"]
	runID := stringField(tool.Result, "runId")
	tool.Async = background == true || background == "true" || runID != ""
	if runID == "" || stringField(tool.Result, "subagentStatus") != runs.StatusRunning {
		return
	}
	status := runs.Default.Status(runID)
	if status == runs.StatusRunning || runActive && (status == runs.StatusDone || status == runs.StatusFailed) {
		tool.Status = "running"
		return
	}
	delete(tool.Result, "subagentStatus")
	tool.Result["status"], tool.Result["error"] = "error", "The script was stopped before it finished."
	tool.Status = "error"
}

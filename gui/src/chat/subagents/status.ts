import type { ChatToolCall } from "../chatTypes";

export function subagentStatus(tool: ChatToolCall): string {
  return tool.result?.subchatStatus ?? tool.status ?? tool.result?.status ?? "running";
}

export function subagentDisplayStatus(tool: ChatToolCall): string {
	const status = subagentStatus(tool);
	if (status === "done") return "success";
	if (status === "cancelled" || status === "failed" || status === "interrupted" || status === "paused") return "error";
	return status;
}

export function subagentIsActive(status: string): boolean {
  return status === "running" || status === "queued";
}

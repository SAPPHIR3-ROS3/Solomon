import { serverEndpoint } from "../platform";

export async function createProjectWorktree(projectID: string, prompt: string): Promise<string> {
  const endpoint = await serverEndpoint(`/__solomon/projects/${encodeURIComponent(projectID)}/worktrees`);
  const response = await fetch(endpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ prompt }),
  });
  const result = await response.json().catch(() => null);
  if (!response.ok || typeof result?.path !== "string") {
    throw new Error(typeof result?.error === "string" ? result.error : "Unable to create the worktree.");
  }
  return result.path;
}

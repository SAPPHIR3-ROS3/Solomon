import { fetchProjectBranches, fetchProjectWorktrees, projectWorktreeLabel } from "../projects/projects";
import { measureNavigation } from "./navigationPerformance";

export async function fetchProjectContext(projectID: string, signal: AbortSignal, navigationID?: number): Promise<{ branch?: string; worktree?: string }> {
  const [branches, worktrees] = await Promise.allSettled([
    measureNavigation(navigationID, "git.branches", () => fetchProjectBranches(projectID, signal)),
    measureNavigation(navigationID, "git.worktrees", () => fetchProjectWorktrees(projectID, signal)),
  ]);
  const branch = branches.status === "fulfilled" && branches.value.isRepo ? branches.value.current || undefined : undefined;
  if (worktrees.status !== "fulfilled") return { branch };
  const available = worktrees.value.worktrees.filter((worktree) => !worktree.bare);
  const current = available.find((worktree) => worktree.current) ?? available[0];
  if (!current) return { branch };
  return { branch, worktree: available.length === 1 ? "local" : projectWorktreeLabel(current.path) };
}

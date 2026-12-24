import { postJSON, readJSON, serverEndpoint } from "../platform";
import { projectBranchesFromPayload, projectGitHistoryFromPayload, projectGitStatusFromPayload, projectWorktreesFromPayload } from "./projectPayloads";
import { PROJECT_GIT_BRANCH_CHANGED_EVENT, PROJECT_GIT_STATUS_CHANGED_EVENT, PROJECT_FILES_CHANGED_EVENT, type ProjectBranches, type ProjectGitHistory, type ProjectGitStatus, type ProjectWorktrees } from "./projects";

const projectPath = (projectID: string, suffix: string) => `/__solomon/projects/${encodeURIComponent(projectID)}/${suffix}`;

export const GIT_MISSING_MESSAGE = "Git is not installed or not in PATH. Install Git to use repository features.";

export class GitMissingError extends Error {
  constructor() {
    super(GIT_MISSING_MESSAGE);
    this.name = "GitMissingError";
  }
}

async function getGitJSON(path: string, errorLabel: string, signal?: AbortSignal): Promise<unknown> {
  const response = await fetch(await serverEndpoint(path), { signal });
  if (response.status === 424) throw new GitMissingError();
  return readJSON(response, errorLabel);
}

export async function fetchProjectBranches(projectID: string, signal?: AbortSignal): Promise<ProjectBranches> {
  return projectBranchesFromPayload(await getGitJSON(projectPath(projectID, "branches"), "Unable to read project branches", signal));
}

export async function fetchHomeDirectoryBranches(directoryPath: string, signal?: AbortSignal): Promise<ProjectBranches> {
  return projectBranchesFromPayload(await getGitJSON(`/__solomon/home-git-branches?path=${encodeURIComponent(directoryPath)}`, "Unable to read home directory branches", signal));
}

export async function fetchProjectGitHistory(projectID: string, signal?: AbortSignal): Promise<ProjectGitHistory> {
  return projectGitHistoryFromPayload(await getGitJSON(projectPath(projectID, "history"), "Unable to read project Git history", signal));
}

export async function fetchProjectGitStatus(projectID: string, signal?: AbortSignal): Promise<ProjectGitStatus> {
  return projectGitStatusFromPayload(await getGitJSON(projectPath(projectID, "status"), "Unable to read project Git status", signal));
}

export async function commitProjectChanges(projectID: string, message: string, hooks = ""): Promise<void> {
  const response = await fetch(await serverEndpoint(projectPath(projectID, "commit")), {
    body: JSON.stringify({ message, hooks }),
    headers: { "Content-Type": "application/json" },
    method: "POST",
  });
  const payload = await response.json();
  if (!response.ok) throw new Error(typeof payload?.error === "string" ? payload.error : `Unable to commit Git changes: ${response.status}`);
  if (payload?.committed !== true) throw new Error("Unexpected commit response; check Git history before retrying.");
  window.dispatchEvent(new CustomEvent(PROJECT_GIT_STATUS_CHANGED_EVENT, { detail: { projectID } }));
  window.dispatchEvent(new CustomEvent(PROJECT_GIT_BRANCH_CHANGED_EVENT, { detail: { projectID } }));
}

export async function stageProjectChanges(projectID: string, paths: string[]): Promise<ProjectGitStatus> {
  return updateProjectGitIndex(projectID, "stage", paths);
}

export async function unstageProjectChanges(projectID: string, paths: string[]): Promise<ProjectGitStatus> {
  return updateProjectGitIndex(projectID, "unstage", paths);
}

export async function restoreProjectChanges(projectID: string, path: string): Promise<void> {
  await updateProjectGitIndex(projectID, "restore", [path]);
  window.dispatchEvent(new CustomEvent(PROJECT_FILES_CHANGED_EVENT, { detail: { projectID, action: "restore", path } }));
}

async function updateProjectGitIndex(projectID: string, action: "stage" | "unstage" | "restore", paths: string[]): Promise<ProjectGitStatus> {
  const status = projectGitStatusFromPayload(await postJSON(projectPath(projectID, action), { paths }, `Unable to ${action} Git changes`));
  window.dispatchEvent(new CustomEvent(PROJECT_GIT_STATUS_CHANGED_EVENT, { detail: { projectID } }));
  return status;
}

export async function fetchProjectWorktrees(projectID: string, signal?: AbortSignal): Promise<ProjectWorktrees> {
  return projectWorktreesFromPayload(await getGitJSON(projectPath(projectID, "worktrees"), "Unable to read project worktrees", signal));
}

export async function fetchHomeDirectoryWorktrees(directoryPath: string, signal?: AbortSignal): Promise<ProjectWorktrees> {
  return projectWorktreesFromPayload(await getGitJSON(`/__solomon/home-git-worktrees?path=${encodeURIComponent(directoryPath)}`, "Unable to read home directory worktrees", signal));
}

export async function checkoutProjectBranch(projectID: string, branch: string): Promise<ProjectBranches> {
  return projectBranchesFromPayload(await postJSON(projectPath(projectID, "checkout"), { branch }, "Unable to checkout branch"));
}

export async function checkoutHomeDirectoryBranch(directoryPath: string, branch: string): Promise<ProjectBranches> {
  return projectBranchesFromPayload(await postJSON(`/__solomon/home-git-checkout?path=${encodeURIComponent(directoryPath)}`, { branch }, "Unable to checkout home directory branch"));
}

export function sameProjectGitStatus(left: ProjectGitStatus, right: ProjectGitStatus): boolean {
  const sameFiles = (first: Record<string, string>, second: Record<string, string>) => {
    const paths = Object.keys(first);
    return paths.length === Object.keys(second).length && paths.every((path) => first[path] === second[path]);
  };
  return left.isRepo === right.isRepo && left.commitHooks?.digest === right.commitHooks?.digest && sameFiles(left.changes, right.changes) && sameFiles(left.staged, right.staged);
}

export function sameProjectGitHistory(left: ProjectGitHistory, right: ProjectGitHistory): boolean {
  return left.current === right.current && left.isRepo === right.isRepo && JSON.stringify(left.commits) === JSON.stringify(right.commits);
}

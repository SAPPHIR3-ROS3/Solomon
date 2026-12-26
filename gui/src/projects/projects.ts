import { normalizeReasoningEffort } from "./reasoning";
import { onSelectionChange, saveSelection, selectionRevision, selectionSince } from "./selection";
import { getJSON, jsonErrorMessage, postJSON, readJSON, sendJSON, serverEndpoint } from "../platform";
import {
  atMentionSuggestionsFromPayload,
  isProject,
  projectDirectoryEntriesFromPayload,
  projectRemovalInfoFromPayload,
  projectResearchFromPayload,
  projectSidebarDataFromPayload,
} from "./projectPayloads";

export {
  cacheCurrentModel,
  cacheModelVisibility,
  fetchModelCatalog,
  getCachedCurrentModel,
  getCachedModelCatalog,
  getCachedProviderQuotas,
  invalidateModelCatalogCache,
  liveQuotaDetail,
  prefetchModelCatalog,
  prefetchProviderQuotas,
  saveCurrentModel,
  saveMediaModel,
  setModelEnabled,
  connectProvider,
  MODEL_CATALOG_CHANGED_EVENT,
} from "./models";
import type { ModelChoice } from "./models";
export type { ConnectProviderRequest, ModelCatalog, ModelChoice, ModelInfo, ModelVisibility, ProviderCatalog, ProviderQuota, QuotaBar } from "./models";
export { fetchProviderQuotas } from "./models";

export const PROJECT_GIT_BRANCH_CHANGED_EVENT = "solomon:git-branch-changed";
export const PROJECT_GIT_STATUS_CHANGED_EVENT = "solomon:git-status-changed";
export const PROJECTS_CHANGED_EVENT = "solomon:projects-changed";
const USER_NAME_CACHE_KEY = "solomon:user-name";
const HOME_STATS_CACHE_KEY = "solomon:home-stats";
const PROJECT_SIDEBAR_CACHE_KEY = "solomon:project-sidebar";

export type ProjectChatSummary = {
  completed?: boolean;
  id: string;
  lastMessageAt: string;
  title: string;
};

export type ProjectTokenStats = {
  user: number;
  reasoning: number;
  response: number;
  total: number;
};

export type Project = {
  chats: ProjectChatSummary[];
  chatsCollapsed?: boolean;
  pinnedChats?: string[];
  id: string;
  name: string;
  path: string;
  chatCount: number;
  completedCount?: number;
  tokenStats?: ProjectTokenStats;
};

export type CachedHomeStats = {
  chatCount: number;
  tokenStats: ProjectTokenStats;
};

export type ReasoningEffort = "none" | "minimal" | "low" | "medium" | "high" | "xhigh" | "max";

export type SidebarVersion = "v1" | "v2";

export type ProjectSidebarData = {
  fastMode: boolean;
  projects: Project[];
  reasoningEffort: ReasoningEffort;
  sidebarVersion: SidebarVersion;
  userName: string;
};

let projectSidebarCache: ProjectSidebarData | null = readProjectSidebarCache();
let projectSidebarCacheNeedsRefresh = Boolean(projectSidebarCache);
let projectSidebarRequest: Promise<ProjectSidebarData> | null = null;
let projectSidebarPrefetchStarted = false;

export function invalidateProjectSidebarDataCache(): void {
  projectSidebarCache = null;
  projectSidebarCacheNeedsRefresh = false;
}

if (typeof window !== "undefined") {
  window.addEventListener(PROJECTS_CHANGED_EVENT, () => invalidateProjectSidebarDataCache());
  onSelectionChange(() => invalidateProjectSidebarDataCache());
}

export type ProjectRemovalInfo = {
  dataPath: string;
  dataSizeBytes: number;
  projectPath: string;
  projectSizeBytes: number;
};

export type ProjectDirectoryEntry = {
  isDirectory: boolean;
  name: string;
  path: string;
};

export type FilesystemDirectoryListing = {
  entries: ProjectDirectoryEntry[];
  homePath: string;
  path: string;
};

export type ProjectAtMentionSuggestion = {
  isDirectory: boolean;
  path: string;
  tag: string;
};

export type ProjectResearch = {
  error?: string;
  finishedAt: string;
  id: string;
  maxRounds?: number;
  phase: string;
  round?: number;
  sourceCount: number;
  startedAt: string;
  status: string;
  title: string;
};

export type ProjectBranches = {
  branches: string[];
  current: string;
  isRepo: boolean;
};

export type ProjectGitCommit = {
  author: string;
  authoredAt: string;
  hash: string;
  parents: string[];
  refs: string[];
  shortHash: string;
  subject: string;
};

export type ProjectGitHistory = {
  commits: ProjectGitCommit[];
  current: string;
  isRepo: boolean;
};

export type ProjectCommitHook = {
  content: string;
  name: string;
  path: string;
  project: boolean;
};

export type ProjectCommitHooks = {
  digest: string;
  hooks: ProjectCommitHook[];
};

export type ProjectGitStatus = {
  changes: Record<string, string>;
  commitHooks?: ProjectCommitHooks;
  isRepo: boolean;
  staged: Record<string, string>;
};

export function sameProjectDirectoryEntries(left: ProjectDirectoryEntry[] | undefined, right: ProjectDirectoryEntry[]): boolean {
  return Boolean(left && left.length === right.length && left.every((entry, index) => {
    const next = right[index];
    return entry.path === next.path && entry.name === next.name && entry.isDirectory === next.isDirectory;
  }));
}

export { GitMissingError, sameProjectGitStatus, sameProjectGitHistory } from "./git";

export type ProjectWorktree = {
  bare: boolean;
  branch: string;
  current: boolean;
  path: string;
};

export type ProjectWorktrees = {
  worktrees: ProjectWorktree[];
};

export function projectWorktreeLabel(worktreePath: string): string {
  const normalized = worktreePath.replace(/\\/g, "/").replace(/\/+$/, "");
  const parts = normalized.split("/");
  return parts.at(-1) || worktreePath;
}

export async function fetchProjectDirectoryEntries(projectID: string, directoryPath = ""): Promise<ProjectDirectoryEntry[]> {
  return projectDirectoryEntriesFromPayload(await getJSON(`/__solomon/projects/${encodeURIComponent(projectID)}/files?path=${encodeURIComponent(directoryPath)}`, "Unable to read project files"));
}

export async function fetchProjectFile(projectID: string, filePath: string): Promise<string> {
  const response = await fetch(await serverEndpoint(
    `/__solomon/projects/${encodeURIComponent(projectID)}/file?path=${encodeURIComponent(filePath)}`,
  ));
  if (!response.ok) throw new Error(`Unable to read project file: ${response.status}`);
  return response.text();
}

export async function saveProjectFile(projectID: string, filePath: string, content: string): Promise<void> {
  const response = await fetch(await serverEndpoint(
    `/__solomon/projects/${encodeURIComponent(projectID)}/file?path=${encodeURIComponent(filePath)}`,
  ), { body: content, headers: { "Content-Type": "text/plain; charset=utf-8" }, method: "PUT" });
  if (!response.ok) throw new Error(`Unable to save project file: ${response.status}`);
  window.dispatchEvent(new CustomEvent(PROJECT_GIT_STATUS_CHANGED_EVENT, { detail: { projectID } }));
}

export async function fetchHomeDirectoryEntries(directoryPath = "", signal?: AbortSignal): Promise<ProjectDirectoryEntry[]> {
  return projectDirectoryEntriesFromPayload(await getJSON(`/__solomon/home-directories?path=${encodeURIComponent(directoryPath)}`, "Unable to read home directories", { signal }));
}

export async function createFilesystemFolder(parentPath: string, name: string): Promise<ProjectDirectoryEntry> {
  const response = await sendJSON("/__solomon/filesystem-directories", { path: parentPath, name });
  const payload = await response.json();
  if (!response.ok) throw new Error(payload.error || "Unable to create folder.");
  return payload as ProjectDirectoryEntry;
}

export async function fetchFilesystemDirectoryListing(directoryPath = "", signal?: AbortSignal): Promise<FilesystemDirectoryListing> {
  const payload: unknown = await getJSON(`/__solomon/filesystem-directories?path=${encodeURIComponent(directoryPath)}`, "Unable to read directory", { signal });
  if (!payload || typeof payload !== "object") throw new Error("Unable to read directory");
  const record = payload as Record<string, unknown>;
  return {
    entries: projectDirectoryEntriesFromPayload(record.entries),
    homePath: typeof record.homePath === "string" ? record.homePath : "",
    path: typeof record.path === "string" ? record.path : "",
  };
}

export async function fetchProjectAtMentionSuggestions(projectID: string, query: string): Promise<ProjectAtMentionSuggestion[]> {
  return atMentionSuggestionsFromPayload(await getJSON(`/__solomon/projects/${encodeURIComponent(projectID)}/at-mentions?query=${encodeURIComponent(query)}`, "Unable to read project mentions"));
}

export async function fetchProjectResearch(projectID: string): Promise<ProjectResearch[]> {
  return projectResearchFromPayload(await getJSON(`/__solomon/projects/${encodeURIComponent(projectID)}/research`, "Unable to read project research"));
}

export async function fetchProjectResearchReport(projectID: string, researchID: string): Promise<string> {
  const response = await fetch(await serverEndpoint(`/__solomon/projects/${encodeURIComponent(projectID)}/research/${encodeURIComponent(researchID)}/report`));
  if (!response.ok) throw new Error(`Unable to read research report: ${response.status}`);
  return response.text();
}

export { fetchProjectBranches, fetchHomeDirectoryBranches, fetchProjectGitHistory, fetchProjectGitStatus, commitProjectChanges, stageProjectChanges, unstageProjectChanges, restoreProjectChanges, fetchProjectWorktrees, fetchHomeDirectoryWorktrees, checkoutProjectBranch, checkoutHomeDirectoryBranch } from "./git";

export function getCachedProjectSidebarData(): ProjectSidebarData | null {
  return projectSidebarCache ?? readProjectSidebarCache();
}

export function prefetchProjectSidebarData(): void {
  if (projectSidebarPrefetchStarted) return;
  projectSidebarPrefetchStarted = true;
  void startProjectSidebarRequest().catch(() => {
    // The first request is opportunistic; consumers retry when they need data.
  });
}

export async function fetchProjectSidebarData(_signal?: AbortSignal): Promise<ProjectSidebarData> {
  // The shared request deliberately outlives an individual component's
  // AbortController. Consumers still ignore the result after unmounting, but
  // closing and reopening a panel does not start another disk/network scan.
  if (projectSidebarRequest) return projectSidebarRequest;
  if (projectSidebarCache && !projectSidebarCacheNeedsRefresh) return projectSidebarCache;
  return startProjectSidebarRequest();
}

let sidebarChatLimit = 30;

export async function expandProjectSidebar(chatLimit: number): Promise<ProjectSidebarData> {
  if (projectSidebarRequest) await projectSidebarRequest;
  if (chatLimit > sidebarChatLimit) {
    sidebarChatLimit = Math.min(10000, chatLimit);
    projectSidebarCacheNeedsRefresh = true;
  }
  return fetchProjectSidebarData();
}

export async function refreshProjectSidebar(): Promise<ProjectSidebarData> {
  await projectSidebarRequest?.catch(() => undefined);
  invalidateProjectSidebarDataCache();
  return fetchProjectSidebarData();
}

export async function fetchSidebarSearchProjects(chatLimit: number): Promise<Project[]> {
  const payload = await getJSON(`/__solomon/projects?chat_limit=${chatLimit}`, "Unable to load chats");
  return projectSidebarDataFromPayload(payload).projects;
}

function startProjectSidebarRequest(): Promise<ProjectSidebarData> {
  if (projectSidebarRequest) return projectSidebarRequest;
  const stale = projectSidebarCache;
  const startedAtSelection = selectionRevision();
  const withSelection = (data: ProjectSidebarData): ProjectSidebarData => {
    const { fastMode = data.fastMode, reasoningEffort = data.reasoningEffort } = selectionSince(startedAtSelection);
    return { ...data, fastMode, reasoningEffort };
  };
  projectSidebarRequest = (async () => {
    const payload: unknown = await getJSON(`/__solomon/projects?chat_limit=${sidebarChatLimit}`, "Unable to load projects");
    return projectSidebarDataFromPayload(payload);
  })()
    .then((loaded) => {
      const data = withSelection(loaded);
      projectSidebarCache = data;
      projectSidebarCacheNeedsRefresh = false;
      cacheProjectSidebarData(data);
      return data;
    })
    .catch((reason: unknown) => {
      if (stale) return withSelection(stale);
      throw reason;
    })
    .finally(() => {
      projectSidebarRequest = null;
    });
  return projectSidebarRequest;
}

export async function resolveMessageProject(project: Project | null): Promise<Project> {
  // The daemon resolves an empty path to the user's home directory, including
  // on installations where Home has never been registered in the sidebar.
  return project ?? createProjectFromFolder("");
}

export async function createProjectFromFolder(path: string): Promise<Project> {
  const response = await sendJSON("/__solomon/projects", { path });
  if (!response.ok) {
    throw new Error((await jsonErrorMessage(response)) ?? `Unable to create project: ${response.status}`);
  }
  const payload = await readJSON(response, "Unable to create project");
  if (!payload || typeof payload !== "object" || !("project" in payload) || !isProject(payload.project)) {
    throw new Error("Unable to read the created project");
  }
  window.dispatchEvent(new CustomEvent(PROJECTS_CHANGED_EVENT));
  invalidateProjectSidebarDataCache();
  return payload.project;
}

export function getCachedUserName(): string | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage.getItem(USER_NAME_CACHE_KEY);
  } catch {
    return null;
  }
}

export function cacheUserName(userName: string): void {
  try {
    if (typeof window !== "undefined") window.localStorage.setItem(USER_NAME_CACHE_KEY, userName);
  } catch {
    // Local storage can be unavailable in private or restricted browser contexts.
  }
}

export function getCachedHomeStats(): CachedHomeStats | null {
  try {
    if (typeof window === "undefined") return null;
    const raw = window.localStorage.getItem(HOME_STATS_CACHE_KEY);
    if (!raw) return null;

    const payload: unknown = JSON.parse(raw);
    if (!payload || typeof payload !== "object") return null;
    const record = payload as Record<string, unknown>;
    const tokenStats = record.tokenStats;
    if (!tokenStats || typeof tokenStats !== "object") return null;
    const tokenRecord = tokenStats as Record<string, unknown>;
    const isCount = (value: unknown): value is number => typeof value === "number" && Number.isFinite(value) && value >= 0;
    if (!isCount(record.chatCount) || !isCount(tokenRecord.user) || !isCount(tokenRecord.reasoning) || !isCount(tokenRecord.response) || !isCount(tokenRecord.total)) {
      return null;
    }

    return {
      chatCount: record.chatCount,
      tokenStats: {
        reasoning: tokenRecord.reasoning,
        response: tokenRecord.response,
        total: tokenRecord.total,
        user: tokenRecord.user,
      },
    };
  } catch {
    return null;
  }
}

export function cacheHomeStats(project: Project): void {
  try {
    if (typeof window === "undefined") return;
    window.localStorage.setItem(HOME_STATS_CACHE_KEY, JSON.stringify({
      chatCount: project.chatCount,
      tokenStats: project.tokenStats ?? { reasoning: 0, response: 0, total: 0, user: 0 },
    }));
  } catch {
    // Local storage can be unavailable in private or restricted browser contexts.
  }
}

export async function saveUserName(userName: string): Promise<string> {
  const payload = await postJSON("/__solomon/user-name", { userName }, "Unable to save user name", { method: "PUT" });
  if (!payload || typeof payload !== "object" || !("userName" in payload) || typeof payload.userName !== "string") {
    throw new Error("Unable to save user name: invalid response");
  }
  return payload.userName;
}

export async function removeProjectFromSidebar(projectID: string): Promise<void> {
  await removeProject(projectID, false);
}

export async function removeProjectFromDisk(projectID: string): Promise<void> {
  await removeProject(projectID, true);
}

export async function fetchProjectRemovalInfo(projectID: string): Promise<ProjectRemovalInfo> {
  return projectRemovalInfoFromPayload(await getJSON(`/__solomon/projects/${encodeURIComponent(projectID)}/removal-info`, "Unable to read project details"));
}

async function removeProject(projectID: string, removeData: boolean): Promise<void> {
  const response = await fetch(await serverEndpoint(`/__solomon/projects/${encodeURIComponent(projectID)}${removeData ? "/disk" : ""}`), {
    method: "DELETE",
  });
  if (!response.ok) throw new Error(`Unable to remove project: ${response.status}`);
  invalidateProjectSidebarDataCache();
}

export function saveReasoningEffort(effort: string, choice?: ModelChoice): Promise<ReasoningEffort> {
  return choice ? persistReasoningEffort(effort, choice) : saveSelection(() => persistReasoningEffort(effort), (reasoningEffort) => ({ reasoningEffort }));
}

async function persistReasoningEffort(effort: string, choice?: ModelChoice): Promise<ReasoningEffort> {
  const payload = await postJSON("/__solomon/reasoning-effort", { reasoningEffort: effort, provider: choice?.provider, model: choice?.model }, "Unable to save reasoning effort", { method: "PUT", signal: AbortSignal.timeout(15_000) });
  if (!payload || typeof payload !== "object" || !("reasoningEffort" in payload) || typeof payload.reasoningEffort !== "string") {
    throw new Error("Unable to save reasoning effort: invalid response");
  }
  return normalizeReasoningEffort(payload.reasoningEffort);
}

export function saveFastMode(enabled: boolean, choice?: ModelChoice): Promise<boolean> {
  return choice ? persistFastMode(enabled, choice) : saveSelection(() => persistFastMode(enabled), (fastMode) => ({ fastMode }));
}

async function persistFastMode(enabled: boolean, choice?: ModelChoice): Promise<boolean> {
  const payload = await postJSON("/__solomon/fast-mode", { fastMode: enabled, provider: choice?.provider, model: choice?.model }, "Unable to save fast mode", { method: "PUT", signal: AbortSignal.timeout(15_000) });
  if (!payload || typeof payload !== "object" || !("fastMode" in payload) || typeof payload.fastMode !== "boolean") {
    throw new Error("Unable to save fast mode: invalid response");
  }
  return payload.fastMode;
}

export { normalizeReasoningEffort } from "./reasoning";

function cacheProjectSidebarData(data: ProjectSidebarData): void {
  try {
    if (typeof window !== "undefined") window.localStorage.setItem(PROJECT_SIDEBAR_CACHE_KEY, JSON.stringify(data));
  } catch {
    // The cache is only an optimization; storage quotas and restrictions are safe to ignore.
  }
}

function readProjectSidebarCache(): ProjectSidebarData | null {
  try {
    if (typeof window === "undefined") return null;
    const raw = window.localStorage.getItem(PROJECT_SIDEBAR_CACHE_KEY);
    if (!raw) return null;
    const payload: unknown = JSON.parse(raw);
    if (!payload || typeof payload !== "object" || !("projects" in payload) || !Array.isArray(payload.projects)) return null;
    return projectSidebarDataFromPayload(payload);
  } catch {
    return null;
  }
}

export { PROJECT_FILES_CHANGED_EVENT, operateProjectFile, type ProjectFileOperation, type ProjectFilesChanged } from "./files";
export { getCachedProjectSlashCommands, fetchProjectSlashCommands } from "./slash";
export type { SlashCommandSuggestion } from "./slash";

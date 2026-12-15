import { Environment } from "../wailsjs/runtime/runtime";

export type ClientSurface = "web" | "desktop";
export type ClientOS = "macos" | "windows" | "linux" | "unknown";

export interface ClientInfo {
  surface: ClientSurface;
  os: ClientOS;
}

type WailsEnvironment = {
  OnFileDrop?: (callback: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean) => void;
  OnFileDropOff?: () => void;
  Environment?: () => Promise<unknown>;
  BrowserOpenURL?: (url: string) => void;
  ClipboardSetText?: (text: string) => Promise<boolean>;
};

type WailsServerBridge = {
  URL: () => Promise<string>;
  AgentPermissionHelperAvailable?: () => Promise<boolean>;
  ChangeAgentUsagePermission?: (access: string, target: string) => Promise<void>;
  ChangeIsolationBackend?: (backend: string) => Promise<void>;
  ChangeAgentWebPermission?: (access: string, target: string) => Promise<void>;
  ChangeAgentFilePermission?: (access: string, target: string) => Promise<void>;
  DaemonRunning?: () => Promise<boolean>;
  SetDaemonEnabled?: (enabled: boolean) => Promise<boolean>;
  SendReport?: (note: string, clientErrors: string[]) => Promise<void>;
  RestartServices?: () => Promise<void>;
  ClipboardImage?: () => Promise<string>;
  ReadDroppedFiles?: (paths: string[]) => Promise<Array<{ name: string; data: string }>>;
  ReadDroppedImages?: (paths: string[]) => Promise<Array<{ name: string; data: string }>>;
};

type WailsDesktopBridge = {
  ModelCatalog: () => Promise<unknown>;
  ConnectProvider?: (request: { APIKey: string; BaseURL: string; Kind: number; Name: string }) => Promise<unknown>;
  SetModelEnabled?: (provider: string, model: string, enabled: boolean) => Promise<unknown>;
  ProjectSidebarData: () => Promise<unknown>;
  HomeDirectoryEntries?: (relativePath: string) => Promise<unknown>;
  ProjectDirectoryEntries?: (projectID: string, directoryPath: string) => Promise<unknown>;
  ProjectAtMentionSuggestions?: (projectID: string, query: string) => Promise<unknown>;
  HomeDirectoryBranches?: (relativePath: string) => Promise<unknown>;
  HomeDirectoryWorktrees?: (relativePath: string) => Promise<unknown>;
  CheckoutHomeDirectoryBranch?: (relativePath: string, branch: string) => Promise<unknown>;
  ProjectResearch?: (projectID: string) => Promise<unknown>;
  ProjectResearchReport?: (projectID: string, researchID: string) => Promise<string>;
  ProjectBranches?: (projectID: string) => Promise<unknown>;
  ProjectGitHistory?: (projectID: string) => Promise<unknown>;
  ProjectGitStatus?: (projectID: string) => Promise<unknown>;
  ProjectWorktrees?: (projectID: string) => Promise<unknown>;
  CheckoutProjectBranch?: (projectID: string, branch: string) => Promise<unknown>;
  ProjectRemovalInfo?: (projectID: string) => Promise<unknown>;
  RemoveProjectFromDisk?: (projectID: string) => Promise<void>;
  RemoveProjectFromSidebar?: (projectID: string) => Promise<void>;
  SaveCurrentModel: (provider: string, model: string) => Promise<unknown>;
  SaveFastMode?: (enabled: boolean) => Promise<boolean>;
  SaveReasoningEffort?: (effort: string) => Promise<string>;
  SaveUserName: (userName: string) => Promise<string>;
  CustomizationRules?: () => Promise<unknown>;
  ReorderCustomizationRules?: (ruleIDs: number[]) => Promise<unknown>;
  UpdateCustomizationRule?: (ruleID: number, text: string) => Promise<unknown>;
  DeleteCustomizationRule?: (ruleID: number) => Promise<unknown>;
  CustomizationSkills?: () => Promise<unknown>;
  CustomizationMcps?: () => Promise<unknown>;
  CustomizationSubagents?: () => Promise<unknown>;
  CustomizationPromptTemplates?: () => Promise<unknown>;
  CustomizationPromptTemplate?: (id: string) => Promise<unknown>;
  UpdateCustomizationPromptTemplate?: (id: string, content: string) => Promise<unknown>;
  ResetCustomizationPromptTemplate?: (id: string) => Promise<unknown>;
  UpdateCustomizationSubagent?: (id: string, detail: string, scores: Array<{ id: string; value: number }>) => Promise<unknown>;
  DeleteCustomizationSubagent?: (id: string) => Promise<unknown>;
  RolesTable?: () => Promise<unknown>;
  SaveRolesTable?: (characteristics: string[]) => Promise<unknown>;
};

declare global {
  interface Window {
    runtime?: WailsEnvironment;
    wails?: unknown;
    go?: {
      main?: WailsBindings;
      app?: WailsBindings;
    };
  }
}

type WailsBindings = {
  DesktopBridge?: WailsDesktopBridge;
  ServerBridge?: WailsServerBridge;
};

export function nativeBindings(): WailsBindings | undefined {
  return window.go?.main ?? window.go?.app;
}

export async function desktopBridge(): Promise<WailsDesktopBridge | undefined> {
  // Wails injects its bindings immediately after the document starts loading.
  // Do not use runtime.Environment as the guard here: on a cold WebView load it
  // can arrive after React has already requested sidebar data.
  if (!isNativeLocation() && !nativeBindings()) return undefined;
  for (let attempt = 0; attempt < 20; attempt += 1) {
    const bridge = nativeBindings()?.DesktopBridge;
    if (bridge) return bridge;
    await new Promise((resolve) => window.setTimeout(resolve, 25));
  }
  return undefined;
}

export function initialClient(): ClientInfo {
  return {
    surface: isWailsDesktop() ? "desktop" : "web",
    os: osFromPlatform(navigator.userAgent),
  };
}

export async function detectClient(): Promise<ClientInfo> {
  const client = initialClient();
  if (client.surface !== "desktop") {
    return client;
  }

  try {
    const environment = await Environment();
    return { ...client, os: osFromPlatform(environment.platform) };
  } catch {
    return client;
  }
}

export function reloadPage(): void {
  const { pathname, search, hash } = window.location;
  if (isWailsDesktop() && !pathname.endsWith("/")) window.location.replace(`${pathname}/${search}${hash}`);
  else window.location.reload();
}

export async function serverEndpoint(path: string): Promise<string> {
  if (!isWailsDesktop()) return path;

  const serverURL = await getDesktopServerURL();
  if (serverURL) return `${serverURL.replace(/\/$/, "")}${path}`;

  if (!isNativeLocation()) return path;
  throw new Error("Solomon daemon is unavailable. Start it with solomon server start.");
}

function getDesktopServerURL(): Promise<string> {
  return new Promise((resolve) => {
    let attempt = 0;
    const resolveURL = () => {
      const bridge = nativeBindings()?.ServerBridge;
      if (!bridge && attempt++ < 10) {
        window.setTimeout(resolveURL, 25);
        return;
      }
      if (!bridge) {
        resolve("");
        return;
      }
      void bridge.URL().then((url) => resolve(url.trim())).catch(() => resolve(""));
    };
    resolveURL();
  });
}

function isNativeLocation(): boolean {
  return window.location.hostname === "wails.localhost" || (window.location.protocol === "wails:" && window.location.hostname === "wails");
}

function isWailsDesktop(): boolean {
  return isNativeLocation() || Boolean(nativeBindings()) || typeof window.runtime?.Environment === "function";
}

function osFromPlatform(platform: string): ClientOS {
  const normalized = platform.toLowerCase();
  if (normalized.includes("darwin") || normalized.includes("mac")) {
    return "macos";
  }
  if (normalized.includes("win")) {
    return "windows";
  }
  if (normalized.includes("linux")) {
    return "linux";
  }
  return "unknown";
}

export async function getJSON(path: string, errorLabel: string, init?: RequestInit): Promise<unknown> {
  return readJSON(await fetch(await serverEndpoint(path), init), errorLabel);
}

export async function postJSON(path: string, body: unknown, errorLabel: string, init?: RequestInit): Promise<unknown> {
  return readJSON(await sendJSON(path, body, init), errorLabel);
}

export async function sendJSON(path: string, body: unknown, init?: RequestInit): Promise<Response> {
  const headers = new Headers(init?.headers);
  if (!headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  return fetch(await serverEndpoint(path), { method: "POST", ...init, headers, body: JSON.stringify(body) });
}

export async function readJSON(response: Response, errorLabel: string): Promise<unknown> {
  if (!response.ok) throw new Error(`${errorLabel}: ${response.status}`);
  return response.json();
}

export async function jsonErrorMessage(response: Response): Promise<string | undefined> {
  const payload: unknown = await response.json().catch(() => null);
  if (payload && typeof payload === "object" && "error" in payload && typeof payload.error === "string") {
    return payload.error;
  }
}

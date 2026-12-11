import { serverEndpoint } from "../platform";

export const fileAccessLevels = ["none", "workspace", "user", "system"] as const;
export const webAccessLevels = ["none", "ask", "ask-new-links", "open"] as const;
export const usageAccessLevels = ["read-only", "ask", "ask-execution", "full"] as const;

export type UsageAccessLevel = typeof usageAccessLevels[number];
export const usageAccessLabels: Record<UsageAccessLevel, string> = { "read-only": "Read only", ask: "Ask first", "ask-execution": "Ask for execution", full: "Full access" };

export type WebAccessLevel = typeof webAccessLevels[number];

export const webAccessLabels: Record<WebAccessLevel, string> = {
  none: "No access", ask: "Ask first", "ask-new-links": "Ask for new links", open: "Open web",
};

export type FileAccessLevel = typeof fileAccessLevels[number];

export type PermissionDefaults = {
  files: FileAccessLevel;
  maxFiles: FileAccessLevel;
  web: WebAccessLevel;
  maxWeb: WebAccessLevel;
  usage: UsageAccessLevel;
  maxUsage: UsageAccessLevel;
  backend: string;
};

export async function fetchPermissionDefaults(signal: AbortSignal): Promise<PermissionDefaults> {
  const endpoint = await serverEndpoint("/__solomon/agent-permissions");
  const response = await fetch(endpoint, { signal });
  if (!response.ok) throw new Error("Could not load permission defaults.");
  return response.json();
}

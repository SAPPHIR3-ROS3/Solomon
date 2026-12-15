const urlPattern = /\b(?:https?|wss?|ftp):\/\/[^\s'"`<>|;)]+/gi;
const ipPattern = /\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b|\[[0-9a-f:]+\](?::\d{1,5})?/gi;
const wrappers = new Set(["sudo", "env", "nohup", "time", "exec", "command"]);

export type UsageWebSummary = { command: string; targets: string[] };

export function usageWebSummary(args: unknown): UsageWebSummary | null {
  const text = commandText(args);
  if (!text) return null;
  const targets = [...new Set([...text.matchAll(urlPattern), ...text.matchAll(ipPattern)].map((match) => match[0]))]
    .filter((target, _, all) => !all.some((other) => other !== target && other.includes(target)));
  if (!targets.length) return null;
  const segment = text.split(/\|\||&&|[|;\n]/).find((part) => part.includes(targets[0])) ?? text;
  return { command: mainCommand(segment), targets };
}

function commandText(args: unknown): string {
  if (typeof args === "string") return args;
  if (!args || typeof args !== "object") return "";
  const record = args as Record<string, unknown>;
  for (const key of ["command", "cmd", "script", "url"]) {
    const value = record[key];
    if (typeof value === "string" && value.trim()) return value;
  }
  return "";
}

function mainCommand(segment: string): string {
  const tokens = segment.trim().split(/\s+/);
  for (const token of tokens) {
    const word = token.replace(/^['"(]+|['")]+$/g, "");
    if (!word || wrappers.has(word) || /^[A-Za-z_][A-Za-z0-9_]*=/.test(word) || word.startsWith("-")) continue;
    return word.split("/").pop() || word;
  }
  return tokens[0] ?? "";
}

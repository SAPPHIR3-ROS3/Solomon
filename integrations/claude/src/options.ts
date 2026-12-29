import { createSdkMcpServer, tool } from "@anthropic-ai/claude-agent-sdk";
import { z } from "zod";
import { plainText, type Block } from "./history.ts";
import type { ToolDefinition } from "./server.ts";

const toolPrefix = "mcp__solomon__";
const maxResultChars = 500_000;
const maxResultTokens = "250000";

export function workingDirectory() {
  return process.env.SOLOMON_CLAUDE_CWD || process.cwd();
}

function childEnv(): Record<string, string | undefined> {
  for (const key of ["ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL"]) {
    if (process.env[key]) throw new Error("Unset " + key + " before using the Claude subscription sidecar");
  }
  const env: Record<string, string | undefined> = {
    ...process.env,
    CLAUDE_AGENT_SDK_CLIENT_APP: "solomon-sidecar",
    CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS: "0",
    ENABLE_CLAUDEAI_MCP_SERVERS: "false",
    MAX_MCP_OUTPUT_TOKENS: maxResultTokens,
  };
  delete env.SOLOMON_CLAUDE_TOKEN;
  return env;
}

export function options(executable: string, model: string, system: string, abort: AbortController, effort?: string, maxOutputTokens?: number) {
  return {
    model: model || undefined,
    effort: ["low", "medium", "high", "xhigh", "max"].includes(effort ?? "") ? effort as "low" | "medium" | "high" | "xhigh" | "max" : undefined,
    cwd: workingDirectory(),
    abortController: abort,
    tools: [] as string[],
    skills: [] as string[],
    settingSources: [] as Array<"user" | "project" | "local">,
    permissionMode: "default" as const,
    persistSession: false as boolean,
    pathToClaudeCodeExecutable: executable || undefined,
    systemPrompt: system ? { type: "preset" as const, preset: "claude_code" as const, append: system } : { type: "preset" as const, preset: "claude_code" as const },
    env: { ...childEnv(), ...(maxOutputTokens ? { CLAUDE_CODE_MAX_OUTPUT_TOKENS: String(maxOutputTokens) } : {}) },
    disallowedTools: ["Bash", "Read", "Edit", "Write", "Grep", "Glob", "WebFetch", "WebSearch", "Task", "Skill", "NotebookEdit"],
    canUseTool: async (name: string) => name.startsWith(toolPrefix) ? { behavior: "allow" as const } : { behavior: "deny" as const, message: "Solomon executes this tool" },
  };
}

export function user(prompt: Block[]) {
  const content = prompt.some((block) => block.type === "image") ? prompt : plainText(prompt);
  return { type: "user", message: { role: "user", content }, parent_tool_use_id: null };
}

export function toolContent(output: Block[]) {
  const content = output.map((block) => block.type === "text" ? { type: "text" as const, text: block.text } : { type: "image" as const, data: block.source.data, mimeType: block.source.media_type });
  return { content: content.length ? content : [{ type: "text" as const, text: "(no output)" }] };
}

export function toolServer(tools: ToolDefinition[], answer: (id: string) => Promise<Block[]>) {
  const names = new Map<string, string>();
  const definitions = tools.flatMap((entry) => {
    const name = entry.function?.name || "";
    if (!name) return [];
    names.set(toolPrefix + name.replace(/[^a-zA-Z0-9_-]/g, "_"), name);
    const parameters = entry.function?.parameters;
    // The schema only describes the input: Solomon validates it, so the SDK must never reject a call.
    const schema = z.object({}).passthrough().meta(parameters && typeof parameters === "object" ? parameters as Record<string, unknown> : {});
    const definition = tool(name, entry.function?.description || name, schema as any, async (_input: unknown, extra: unknown) => {
      const id = (extra as { _meta?: Record<string, unknown> })._meta?.["claudecode/toolUseId"];
      if (typeof id !== "string") throw new Error("Claude Code did not identify this tool call");
      return toolContent(await answer(id));
    });
    return [{ ...definition, _meta: { "anthropic/maxResultSizeChars": maxResultChars } }];
  });
  return { names, server: createSdkMcpServer({ name: "solomon", alwaysLoad: true, tools: definitions }) };
}

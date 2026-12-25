import providerNames from "../assets/providerNames.json";
import { logoURL } from "./logoURL/served";

const available = new Set(providerNames);

const aliases: Record<string, string> = {
  chatgpt: "openai", codex: "openai", "openai-codex": "openai",
  claude: "anthropic", "claude-code": "anthropic", gemini: "google",
  "google-gemini": "google", "githubcopilot": "github-copilot",
  bedrock: "amazon-bedrock", together: "togetherai", fireworks: "fireworks-ai",
  ollama: "ollama-cloud",
};

export function providerLogo(provider: string): string | undefined {
  const normalized = provider.trim().toLowerCase().replace(/\s+/g, "");
  const base = normalized.replace(/(?:subscription|sub)$/, "");
  const key = aliases[normalized] ?? aliases[base] ?? base;
  return available.has(key) ? logoURL(key) : undefined;
}


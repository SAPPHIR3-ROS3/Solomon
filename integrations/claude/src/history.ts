import { createHash } from "node:crypto";

export type ToolCall = {
  id: string;
  name: string;
  arguments: string;
};

export type ChatMessage = {
  role: string;
  content?: unknown;
  tool_calls?: ToolCall[];
  tool_call_id?: string;
};

export type Mark = {
  count: number;
  digest: string;
  calls: string[];
};

export type Block =
  | { type: "text"; text: string }
  | { type: "image"; source: { type: "base64"; media_type: string; data: string } };

export type ToolResult = { id: string; output: Block[] };

export type Step = { results: ToolResult[]; prompt: Block[] };

const imageTypes = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

function image(part: { image_url?: unknown }): Block | null {
  const value = part.image_url;
  const url = typeof value === "string" ? value : value && typeof value === "object" ? (value as { url?: unknown }).url : undefined;
  if (typeof url !== "string") return null;
  const match = /^data:([^;,]+);base64,(.*)$/s.exec(url);
  if (!match || !imageTypes.has(match[1].toLowerCase())) return null;
  return { type: "image", source: { type: "base64", media_type: match[1].toLowerCase(), data: match[2] } };
}

export function blocks(content: unknown): Block[] | null {
  if (typeof content === "string") return content ? [{ type: "text", text: content }] : [];
  if (content == null) return [];
  if (!Array.isArray(content)) return null;
  const out: Block[] = [];
  for (const part of content) {
    if (!part || typeof part !== "object") return null;
    const record = part as { type?: string; text?: string; image_url?: unknown };
    if (record.type === "text" && typeof record.text === "string") {
      if (record.text) out.push({ type: "text", text: record.text });
      continue;
    }
    if (record.type === "image_url") {
      const block = image(record);
      if (!block) return null;
      out.push(block);
      continue;
    }
    return null;
  }
  return out;
}

export function plainText(content: Block[]): string {
  return content.map((block) => block.type === "text" ? block.text : "").join("");
}

function hasImages(content: Block[]): boolean {
  return content.some((block) => block.type === "image");
}

function fingerprint(content: Block[]): string[] {
  return content.map((block) => block.type === "text" ? "t:" + block.text : "i:" + block.source.media_type + ":" + createHash("sha256").update(block.source.data).digest("hex"));
}

function canonical(message: ChatMessage): string {
  return JSON.stringify({
    role: message.role,
    content: fingerprint(blocks(message.content) || []),
    tool_calls: (message.tool_calls || []).map((call) => ({ id: call.id, name: call.name, arguments: call.arguments })),
    tool_call_id: message.tool_call_id || "",
  });
}

function digest(messages: ChatMessage[]): string {
  const hash = createHash("sha256");
  for (const message of messages) hash.update(canonical(message) + "\n");
  return hash.digest("hex");
}

function conversation(messages: ChatMessage[]): ChatMessage[] {
  return messages.filter((message) => message.role !== "system");
}

export function markOf(messages: ChatMessage[], answer: { content: string; toolCalls: ToolCall[] }): Mark {
  const accepted = conversation(messages).concat([{ role: "assistant", content: answer.content, tool_calls: answer.toolCalls }]);
  return { count: accepted.length, digest: digest(accepted), calls: answer.toolCalls.map((call) => call.id) };
}

function following(mark: Mark, incoming: ChatMessage[]): ChatMessage[] {
  const messages = conversation(incoming);
  return messages.length > mark.count && digest(messages.slice(0, mark.count)) === mark.digest ? messages.slice(mark.count) : [];
}

function content(message: ChatMessage): Block[] {
  return blocks(message.content) || [];
}

function join(messages: ChatMessage[]): Block[] {
  if (!messages.length) return [];
  return messages.map(content).reduce((prompt, part) => [...prompt, { type: "text", text: "\n\n" }, ...part]);
}

// Chat Completions cannot put images in tool messages, so Solomon sends the images tools read
// as one user message right after the tool results. They are folded into the last tool result,
// where Claude expects them, instead of becoming a separate user turn.
function toolResults(calls: string[], next: ChatMessage[]): Step | null {
  const answers = new Map(next.slice(0, calls.length).filter((message) => message.role === "tool").map((message) => [message.tool_call_id, message]));
  if (!calls.every((id) => answers.has(id))) return null;
  const results = calls.map((id) => ({ id, output: content(answers.get(id)!) }));
  let rest = next.slice(calls.length);
  if (!rest.every((message) => message.role === "user")) return null;
  if (rest.length && hasImages(content(rest[0]))) {
    results[results.length - 1].output = results[results.length - 1].output.concat(content(rest[0]));
    rest = rest.slice(1);
  }
  return { results, prompt: join(rest) };
}

export function continuation(mark: Mark, incoming: ChatMessage[]): Step | null {
  const next = following(mark, incoming);
  if (!next.length) return null;
  if (mark.calls.length) return toolResults(mark.calls, next);
  return next.every((message) => message.role === "user") ? { results: [], prompt: join(next) } : null;
}

export function resumption(mark: Mark, incoming: ChatMessage[]): Block[] | null {
  const next = following(mark, incoming);
  if (!next.length) return null;
  return next.every((message) => message.role === "user") ? join(next) : transcript(next, "The messages that followed your last answer are listed below as text.");
}

export function systemPrompt(messages: ChatMessage[]): string {
  return messages.filter((message) => message.role === "system").map((message) => plainText(content(message))).join("\n");
}

export function replay(incoming: ChatMessage[]): Block[] {
  const messages = conversation(incoming);
  return messages.length === 1 && messages[0].role === "user" ? content(messages[0]) : transcript(messages, "The conversation so far is replayed below as text.");
}

export function assertSupported(incoming: ChatMessage[]) {
  if (incoming.some((message) => blocks(message.content) == null)) {
    throw new Error("Claude sidecar only accepts text and base64 PNG, JPEG, GIF or WebP images; unsupported content is not imported");
  }
}

function append(out: Block[], block: Block) {
  const last = out[out.length - 1];
  if (block.type === "text" && last && last.type === "text") out[out.length - 1] = { type: "text", text: last.text + block.text };
  else out.push(block);
}

// transcript turns messages that no Claude session holds into one prompt, as the Cursor sidecar
// does for every request, so an edited or branched chat continues instead of failing.
// Images stay in place between the text of the turn that carried them.
function transcript(messages: ChatMessage[], lead: string): Block[] {
  const out: Block[] = [{ type: "text", text: lead + " Continue from the last message, calling tools only through the tools you are given." }];
  for (const message of messages) {
    const header = message.role === "tool" ? "[tool result " + (message.tool_call_id || "") + "]" : "[" + message.role + "]";
    append(out, { type: "text", text: "\n\n" + header });
    const body = content(message);
    if (body.length) append(out, { type: "text", text: "\n" });
    for (const block of body) append(out, block);
    for (const call of message.tool_calls || []) append(out, { type: "text", text: "\n<tool_call name=\"" + call.name + "\">" + call.arguments + "</tool_call>" });
  }
  return out;
}

export function normalizeMessages(messages: ChatMessage[]): ChatMessage[] {
  return messages.map((message) => {
    const record = message as ChatMessage & { tool_calls?: Array<ToolCall & { function?: { name?: string; arguments?: string } }> };
    return {
      role: record.role,
      content: record.content,
      tool_call_id: record.tool_call_id,
      tool_calls: (record.tool_calls || []).map((call) => ({ id: call.id, name: call.name || call.function?.name || "", arguments: call.arguments || call.function?.arguments || "{}" })),
    };
  });
}

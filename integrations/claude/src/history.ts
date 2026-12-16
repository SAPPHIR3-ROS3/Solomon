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

export type Produced = {
  content: string;
  tools: ToolCall[];
};

export type Block =
  | { type: "text"; text: string }
  | { type: "image"; source: { type: "base64"; media_type: string; data: string } };

export type Action =
  | { type: "start"; system: string; prompt: Block[] }
  | { type: "user"; prompt: Block[] }
  | { type: "tools"; results: Array<{ id: string; output: Block[] }> }
  | { type: "reject"; reason: string };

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

function same(left: ChatMessage[], right: ChatMessage[]): boolean {
  if (left.length !== right.length) return false;
  return left.every((message, index) => canonical(message) === canonical(right[index]));
}

function content(message: ChatMessage): Block[] {
  return blocks(message.content) || [];
}

const diverged: Action = { type: "reject", reason: "Claude sidecar history diverged from the live official session" };

// Chat Completions cannot put images in tool messages, so Solomon sends the images tools read
// as one user message right after the tool results. They are folded into the last tool result,
// where Claude expects them, instead of becoming a separate user turn.
function toolResults(produced: Produced, results: ChatMessage[]): Action {
  const count = produced.tools.length;
  const images = results.length === count + 1 ? results[count] : undefined;
  if (results.length !== count && !(images && images.role === "user" && hasImages(content(images)))) return diverged;
  if (!produced.tools.every((call, index) => results[index].role === "tool" && results[index].tool_call_id === call.id)) return diverged;
  const outputs = produced.tools.map((call, index) => ({ id: call.id, output: content(results[index]) }));
  if (images) outputs[count - 1].output = outputs[count - 1].output.concat(content(images));
  return { type: "tools", results: outputs };
}

export function nextAction(accepted: ChatMessage[], produced: Produced | null, incoming: ChatMessage[]): Action {
  if (incoming.some((message) => blocks(message.content) == null)) {
    return { type: "reject", reason: "Claude sidecar only accepts text and base64 PNG, JPEG, GIF or WebP images; unsupported content is not imported" };
  }
  if (!produced) {
    if (accepted.length === 0) {
      const body = incoming.filter((message) => message.role !== "system");
      const system = incoming.filter((message) => message.role === "system").map((message) => plainText(content(message))).join("\n");
      if (body.length !== 1 || body[0].role !== "user") return { type: "start", system, prompt: transcript(body) };
      return { type: "start", system, prompt: content(body[0]) };
    }
    if (incoming.length !== accepted.length + 1 || !same(incoming.slice(0, accepted.length), accepted) || incoming[incoming.length - 1].role !== "user") return diverged;
    return { type: "user", prompt: content(incoming[incoming.length - 1]) };
  }
  const assistant: ChatMessage = { role: "assistant", content: produced.content, tool_calls: produced.tools };
  if (produced.tools.length === 0) {
    const expected = accepted.concat([assistant]);
    if (incoming.length !== expected.length + 1 || !same(incoming.slice(0, expected.length), expected) || incoming[incoming.length - 1].role !== "user") return diverged;
    return { type: "user", prompt: content(incoming[incoming.length - 1]) };
  }
  const head = incoming[accepted.length];
  if (!head || canonical(head) !== canonical(assistant)) return diverged;
  return toolResults(produced, incoming.slice(accepted.length + 1));
}

function append(out: Block[], block: Block) {
  const last = out[out.length - 1];
  if (block.type === "text" && last && last.type === "text") out[out.length - 1] = { type: "text", text: last.text + block.text };
  else out.push(block);
}

// transcript replays a history no live session holds as one prompt, as the Cursor sidecar does
// for every request, so a restarted, edited or re-modelled chat continues instead of failing.
// Images stay in place between the text of the turn that carried them.
export function transcript(messages: ChatMessage[]): Block[] {
  const out: Block[] = [{ type: "text", text: "The conversation so far is replayed below as text. Continue from its last message, calling tools only through the tools you are given." }];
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

import type { ChatMessage } from "../chatTypes";
import { isInternalToolCorrection } from "../corrections";

const PREVIEW_LENGTH = 400;

export type TurnPreview = { prompt: string; reply: string };
export type TurnRange = { first: number; last: number };

export function promptIndexes(messages: ChatMessage[]): number[] {
  return messages.flatMap((message, index) => (
    message.role === "user" && message.kind !== "compaction" && !isInternalToolCorrection(message) ? [index] : []
  ));
}

export function turnPreview(messages: ChatMessage[], promptIndex: number): TurnPreview {
  const message = messages[promptIndex];
  let reply = "";
  for (let index = promptIndex + 1; index < messages.length; index += 1) {
    const next = messages[index];
    if (next.kind === "compaction") continue;
    if (next.role === "user" && !isInternalToolCorrection(next)) break;
    if (next.role === "assistant" && next.content.trim()) reply = next.content;
  }
  const attachments = message?.images?.map((image) => image.name).filter(Boolean).join(", ");
  return { prompt: collapse(message?.content ?? "") || attachments || "User message", reply: plainText(reply) };
}

export function clampOffset(offset: number, turns: number, ticks: number): number {
  return Math.min(Math.max(0, turns - ticks), Math.max(0, offset));
}

export function offsetShowing(turn: number, offset: number, turns: number, ticks: number): number {
  return clampOffset(turn < offset ? turn : turn >= offset + ticks ? turn - ticks + 1 : offset, turns, ticks);
}

export function turnAt(offset: number, height: number, turns: number): number {
  if (turns < 2 || height <= 0) return 0;
  return Math.round(Math.min(1, Math.max(0, offset / height)) * (turns - 1));
}

export function visibleTurns(tops: (number | undefined)[], top: number, bottom: number): TurnRange | null {
  let first = -1;
  let last = -1;
  tops.forEach((start, index) => {
    if (start === undefined || start >= bottom) return;
    if ((tops[index + 1] ?? Infinity) <= top) return;
    if (first < 0) first = index;
    last = index;
  });
  return first < 0 ? null : { first, last };
}

function collapse(text: string) {
  return text.slice(0, PREVIEW_LENGTH * 2).replace(/\s+/g, " ").trim().slice(0, PREVIEW_LENGTH);
}

function plainText(markdown: string) {
  return collapse(markdown.slice(0, PREVIEW_LENGTH * 4)
    .replace(/```[\s\S]*?(?:```|$)/g, " ")
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/^\s*(?:#{1,6}|>|[-*+])\s+/gm, "")
    .replace(/\*\*|`/g, ""));
}

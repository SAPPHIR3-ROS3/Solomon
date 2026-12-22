export function mergeReply(draft: string, previous: string, reply: string): string {
  if (previous && draft.endsWith(previous)) return draft.slice(0, draft.length - previous.length) + reply;
  return draft.trim() ? `${draft.trimEnd()}\n${reply}` : reply;
}

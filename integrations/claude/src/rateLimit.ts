export class ClaudeRateLimitError extends Error {
  readonly resetsAt?: number;

  constructor(message: string, resetsAt?: number) {
    super(message || "Claude rate limit reached");
    this.resetsAt = resetsAt;
  }

  payload() {
    return { type: "rate_limit_error", message: this.message, resets_at: this.resetsAt };
  }
}

export function isClaudeLimitNotice(text: string): boolean {
  return /^you['’]ve hit your (?:(?:\d+-hour|weekly)(?: [\w-]+)? )?limit(?:[.!]?\s*$|\s*·\s*resets\b)/i.test(text.trimStart());
}

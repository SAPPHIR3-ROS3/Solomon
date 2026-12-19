export type Usage = {
  promptTokens: number;
  completionTokens?: number;
  cachedTokens?: number;
  cacheWriteTokens?: number;
  referenceCostUSD?: number;
};

type Counters = { input: number; output: number; read: number; write: number };

function counters(raw: any): Counters | undefined {
  if (!raw || !Number.isSafeInteger(raw.input_tokens) || !Number.isSafeInteger(raw.output_tokens)) return;
  return { input: raw.input_tokens, output: raw.output_tokens, read: raw.cache_read_input_tokens ?? 0, write: raw.cache_creation_input_tokens ?? 0 };
}

export class TurnUsage {
  private messages = new Map<string, Counters>();
  private previousCost = 0;
  private sessionID?: string;
  private sent: Counters = { input: 0, output: 0, read: 0, write: 0 };

  assistant(id: unknown, raw: unknown) {
    const usage = counters(raw);
    if (typeof id === "string" && usage) this.messages.set(id, usage);
  }

  take(result?: { usage?: unknown; total_cost_usd?: unknown; session_id?: string }): Usage | undefined {
    const total = result ? counters(result.usage) : (this.messages.size ? this.sumMessages() : undefined);
    if (result?.session_id && result.session_id !== this.sessionID) {
      this.previousCost = 0;
      this.sessionID = result.session_id;
    }
    const cost = result?.total_cost_usd;
    let referenceCostUSD: number | undefined;
    if (typeof cost === "number" && Number.isFinite(cost) && cost >= this.previousCost) {
      referenceCostUSD = cost - this.previousCost;
      this.previousCost = cost;
    }
    let usage: Usage | undefined;
    if (total) {
      const read = Math.max(0, total.read - this.sent.read);
      const write = Math.max(0, total.write - this.sent.write);
      usage = {
        promptTokens: Math.max(0, total.input - this.sent.input) + read + write,
        completionTokens: result ? total.output : undefined,
        cachedTokens: read,
        cacheWriteTokens: write,
        referenceCostUSD,
      };
      this.sent = total;
    }
    if (result) {
      this.messages.clear();
      this.sent = { input: 0, output: 0, read: 0, write: 0 };
    }
    return usage;
  }

  private sumMessages(): Counters {
    const total = { input: 0, output: 0, read: 0, write: 0 };
    for (const usage of this.messages.values()) {
      total.input += usage.input;
      total.output += usage.output;
      total.read += usage.read;
      total.write += usage.write;
    }
    return total;
  }
}

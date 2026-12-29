export type Usage = {
  promptTokens: number;
  completionTokens?: number;
  cachedTokens?: number;
  cacheWriteTokens?: number;
  referenceCostUSD?: number;
};

type Counters = { input: number; output: number; read: number; write: number };

function counters(raw: any): Counters {
  const count = (value: unknown) => Number.isSafeInteger(value) ? value as number : 0;
  return { input: count(raw?.input_tokens), output: count(raw?.output_tokens), read: count(raw?.cache_read_input_tokens), write: count(raw?.cache_creation_input_tokens) };
}

export class RequestUsage {
  private done: Counters[] = [];
  private raw: Record<string, unknown> | undefined;

  update(usage: Record<string, unknown> | undefined) {
    const known = Object.entries(usage ?? {}).filter(([, value]) => value != null);
    if (known.length) this.raw = { ...this.raw, ...Object.fromEntries(known) };
  }

  finishMessage() {
    if (this.raw) this.done.push(counters(this.raw));
    this.raw = undefined;
  }

  total(result?: { usage?: unknown }): Usage | undefined {
    if (!this.done.length && result?.usage) this.done.push(counters(result.usage));
    if (!this.done.length) return;
    const sum = (key: keyof Counters) => this.done.reduce((total, message) => total + message[key], 0);
    const read = sum("read");
    const write = sum("write");
    return { promptTokens: sum("input") + read + write, completionTokens: sum("output"), cachedTokens: read, cacheWriteTokens: write };
  }
}

export function totalCost(result: { total_cost_usd?: unknown }): number | undefined {
  const cost = result.total_cost_usd;
  return typeof cost === "number" && Number.isFinite(cost) ? cost : undefined;
}

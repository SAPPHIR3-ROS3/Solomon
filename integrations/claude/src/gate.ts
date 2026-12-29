import { log, shortID } from "./log.ts";
import { saturated, type Gauge, type Resource } from "./resources.ts";

export type QueueStatus = { position: number; reasons: Resource[] };
export type Slot = { started(): void; leave(): void };
export type Residents = { count(): number; evict(): void };
type Ticket = { conversation?: string; queuedAt: number; status: string; notify: (status: QueueStatus) => void; grant: (slot: Slot) => void; fail: (error: Error) => void };

function percent(value: number) {
  return Math.round(value * 100);
}

export class Gate {
  private running = new Set<{ starting: boolean }>();
  private queue: Ticket[] = [];
  private timer: ReturnType<typeof setInterval> | undefined;
  private gauge: Gauge;
  private residents: Residents;
  private sampleMs: number;
  constructor(gauge: Gauge, sampleMs: number, residents: Residents) {
    this.residents = residents;
    this.gauge = gauge;
    this.sampleMs = sampleMs;
  }

  enter(conversation: string | undefined, notify: (status: QueueStatus) => void, signal: AbortSignal): Promise<Slot> {
    if (signal.aborted) return Promise.reject(new Error("Claude sidecar request cancelled"));
    this.watch();
    if (!this.queue.length && !this.blockers().length) return Promise.resolve(this.open());
    return new Promise<Slot>((resolve, reject) => {
      const cancel = () => {
        this.queue = this.queue.filter((entry) => entry !== ticket);
        log("info", "queued request cancelled", { chat: shortID(conversation), waited_ms: Date.now() - ticket.queuedAt });
        reject(new Error("Claude sidecar request cancelled"));
        this.drain();
      };
      const settle = <T>(finish: (value: T) => void) => (value: T) => {
        signal.removeEventListener("abort", cancel);
        finish(value);
      };
      const ticket: Ticket = { conversation, queuedAt: Date.now(), status: "", notify, grant: settle(resolve), fail: settle(reject) };
      signal.addEventListener("abort", cancel, { once: true });
      this.queue.push(ticket);
      const load = this.load();
      log("info", "request queued", { chat: shortID(conversation), position: this.queue.length, cpu: percent(load.cpu), memory: percent(load.memory), running: this.running.size });
      this.residents.evict();
      this.announce();
    });
  }

  overloaded(): boolean {
    return saturated(this.load()).length > 0;
  }

  async refresh() {
    await this.gauge.sample();
    if (this.overloaded()) this.residents.evict();
    this.drain();
    if (this.running.size || this.queue.length || this.residents.count()) return;
    clearInterval(this.timer);
    this.timer = undefined;
  }

  close() {
    clearInterval(this.timer);
    const waiting = this.queue;
    this.queue = [];
    for (const ticket of waiting) ticket.fail(new Error("Claude sidecar is shutting down"));
  }

  private watch() {
    if (this.timer) return;
    void this.gauge.sample();
    this.timer = setInterval(() => void this.refresh(), this.sampleMs);
    this.timer.unref();
  }

  private open(): Slot {
    const entry = { starting: true };
    this.running.add(entry);
    return {
      started: () => { entry.starting = false; },
      leave: () => {
        if (this.running.delete(entry)) this.drain();
      },
    };
  }

  private load() {
    return this.gauge.load([...this.running].filter((entry) => entry.starting).length);
  }

  private blockers(): Resource[] {
    return this.running.size ? saturated(this.load()) : [];
  }

  private drain() {
    while (this.queue.length && !this.blockers().length) {
      const ticket = this.queue.shift()!;
      log("info", "queued request admitted", { chat: shortID(ticket.conversation), waited_ms: Date.now() - ticket.queuedAt });
      ticket.notify({ position: 0, reasons: [] });
      ticket.grant(this.open());
    }
    this.announce();
  }

  private announce() {
    const reasons = this.blockers();
    this.queue.forEach((ticket, index) => {
      const status = { position: index + 1, reasons };
      const text = JSON.stringify(status);
      if (text === ticket.status) return;
      ticket.status = text;
      ticket.notify(status);
    });
  }
}

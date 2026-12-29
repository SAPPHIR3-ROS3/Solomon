import { execFile } from "node:child_process";
import { cpus, freemem, totalmem } from "node:os";

export type Load = { cpu: number; memory: number };
export type Resource = "cpu" | "memory";
export type Gauge = { sample(): Promise<void>; load(starting: number): Load };

export const loadLimit = 0.8;
const sessionBytes = 256 * 1024 * 1024;
const minCpuWindowMs = 500;

export function saturated(load: Load): Resource[] {
  return (["cpu", "memory"] as const).filter((resource) => load[resource] >= loadLimit);
}

function cpuTimes() {
  let idle = 0;
  let total = 0;
  for (const { times } of cpus()) {
    idle += times.idle;
    total += times.user + times.nice + times.sys + times.irq + times.idle;
  }
  return { idle, total };
}

function macAvailableMemory(fallback: number): Promise<number> {
  return new Promise((resolve) => {
    execFile("/usr/sbin/sysctl", ["-n", "kern.memorystatus_level"], { timeout: 1000 }, (error, stdout) => {
      const percent = Number(stdout.trim());
      resolve(error || !stdout.trim() || !Number.isFinite(percent) ? fallback : totalmem() * percent / 100);
    });
  });
}

export class SystemGauge implements Gauge {
  private times = cpuTimes();
  private measuredAt = performance.now();
  private cpu = 0;
  private available = process.platform === "darwin" ? totalmem() : freemem();
  async sample() {
    if (performance.now() - this.measuredAt >= minCpuWindowMs) this.measureCpu();
    this.available = process.platform === "darwin" ? await macAvailableMemory(this.available) : freemem();
  }
  private measureCpu() {
    const times = cpuTimes();
    const total = times.total - this.times.total;
    if (total > 0) this.cpu = 1 - (times.idle - this.times.idle) / total;
    this.times = times;
    this.measuredAt = performance.now();
  }
  load(starting: number): Load {
    const cores = Math.max(1, cpus().length);
    return {
      cpu: Math.min(1, this.cpu + starting / cores),
      memory: Math.min(1, 1 - (this.available - starting * sessionBytes) / totalmem()),
    };
  }
}

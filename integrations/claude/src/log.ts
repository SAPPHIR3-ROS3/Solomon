export type Level = "error" | "warning" | "info";

export function shortID(id: string | undefined): string | undefined {
  return id ? id.slice(0, 12) : undefined;
}

export function log(level: Level, event: string, fields: Record<string, unknown> = {}) {
  process.stdout.write(JSON.stringify({ level, event, ...fields }) + "\n");
}

export function reasonOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

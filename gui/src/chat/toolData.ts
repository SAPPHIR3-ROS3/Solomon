export type ToolTable = { columns: string[]; rows: string[][]; note?: string };
export type OutputBlock = { text: string } | { table: ToolTable };

const chatColumns = [["title", "title"], ["last_activity", "last activity"], ["messages", "messages"], ["models", "models"], ["kind", "kind"], ["projectRoot", "project"], ["chatId", "chatId"]];
const matchColumns = [["title", "chat"], ["role", "role"], ["created_at", "date"], ["excerpt", "excerpt"], ["stream", "stream"], ["index", "message"], ["chatId", "chatId"]];

export function readableArguments(args: Record<string, unknown>): string {
  const { intent: _intent, sql, ...others } = args;
  const lines = Object.entries(others).flatMap(([key, value]) => argumentLines(key, value));
  return [typeof sql === "string" ? sql : "", ...lines].filter(Boolean).join("\n");
}

export function readableInput(input: string): string {
  const parsed = jsonObject(input);
  return parsed ? readableArguments(parsed) : input;
}

function argumentLines(key: string, value: unknown): string[] {
  if (value === null || value === undefined || value === "") return [];
  if (Array.isArray(value) && value.every((item) => typeof item !== "object")) return value.length ? [`${key}: ${value.join(", ")}`] : [];
  if (typeof value === "object") return Object.entries(value).flatMap(([name, item]) => argumentLines(`${key}.${name}`, item));
  return [`${key}: ${String(value)}`];
}

export function resultTable(record: Record<string, unknown>): ToolTable | undefined {
  if (Array.isArray(record.columns) && Array.isArray(record.rows) && record.rows.every(Array.isArray)) {
    return {
      columns: record.columns.map(cellText),
      rows: record.rows.map((row: unknown[]) => row.map(cellText)),
      note: textNote(record.truncated),
    };
  }
  for (const [key, columns] of [["chats", chatColumns], ["matches", matchColumns]] as const) {
    const items = record[key];
    if (!Array.isArray(items) || typeof record.total !== "number" || !items.every((item) => typeof item?.chatId === "string")) continue;
    return {
      columns: columns.map(([, label]) => label),
      rows: items.map((item: Record<string, unknown>) => columns.map(([field]) => cellText(item[field]))),
      note: [`${items.length} of ${record.total} ${key}`, textNote(record.incomplete)].filter(Boolean).join("; "),
    };
  }
  return undefined;
}

export function outputBlocks(output: string): OutputBlock[] {
  const parsed = jsonObject(output);
  const whole = parsed && resultTable(parsed);
  if (whole) return [{ table: whole }];
  const lines = output.split("\n");
  const blocks: OutputBlock[] = [];
  let text: string[] = [];
  const flush = () => {
    const value = text.join("\n").replace(/^\n+|\n+$/g, "");
    if (value.trim()) blocks.push({ text: value });
    text = [];
  };
  for (let index = 0; index < lines.length; index++) {
    const columns = tableCells(lines[index]);
    if (columns.length < 2 || !/^-+( \| -+)+$/.test(lines[index + 1] ?? "") || tableCells(lines[index + 1]).length !== columns.length) {
      text.push(lines[index]);
      continue;
    }
    flush();
    const rows: string[][] = [];
    index += 2;
    while (index < lines.length) {
      const cells = tableCells(lines[index]);
      if (cells.length !== columns.length) break;
      rows.push(cells);
      index++;
    }
    index--;
    blocks.push({ table: { columns, rows } });
  }
  flush();
  return blocks;
}

function tableCells(line: string): string[] {
  return line.split(/ \|(?: |$)/).map((cell) => cell.trim());
}

function jsonObject(text: string): Record<string, unknown> | undefined {
  if (!text.trimStart().startsWith("{")) return undefined;
  try {
    const parsed: unknown = JSON.parse(text);
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed as Record<string, unknown> : undefined;
  } catch {
    return undefined;
  }
}

function textNote(value: unknown): string | undefined {
  return typeof value === "string" && value ? value : undefined;
}

function cellText(value: unknown): string {
  if (value === null || value === undefined) return "";
  if (typeof value === "number" && !Number.isInteger(value) && Math.abs(value) >= 0.001) return String(Math.round(value * 10000) / 10000);
  if (Array.isArray(value)) return value.map(cellText).join(", ");
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}

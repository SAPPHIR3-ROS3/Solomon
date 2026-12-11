import { createServer } from "vite";

const snippets = [
  ["go", "func double(n int) int {\n    return n * 2\n}"],
  ["python", "def double_all(values: list[int]) -> list[int]:\n    return [value * 2 for value in values]"],
  ["typescript", "function doubleAll(values: number[]): number[] {\n    return values.map(value => value * 2);\n}"],
  ["sql", "SELECT name, price * 2 AS doubled_price\nFROM products\nORDER BY name;"],
];

const server = await createServer({ configFile: false, logLevel: "silent", server: { middlewareMode: true, watch: null, ws: false } });
try {
  const { cursorTokenizer } = await server.ssrLoadModule("/src/syntax/cursorSyntax.ts");
  const examples = [];
  for (const [label, source] of snippets) {
    const { highlighter, language } = await cursorTokenizer(label, "", true);
    if (!highlighter) throw new Error("Missing fallback grammar: " + label);
    const { tokens } = highlighter.codeToTokens(source, { lang: language, theme: "cursor-dark" });
    examples.push({ language: label, rows: tokens.map(row => row.map(({ content, color }) => ({ content, color }))) });
  }
  process.stdout.write(JSON.stringify(examples) + "\n");
} finally {
  await server.close();
}

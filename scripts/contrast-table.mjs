// Recomputes the WCAG 2.x contrast ratios of the DESIGN.md color table from frontend/src/styles/tokens.css and fails
// when a token value or a ratio in the table differs (DESIGN.md 3, 11).
import { readFileSync } from "node:fs";

const TOKENS = "frontend/src/styles/tokens.css";
const DESIGN = "DESIGN.md";
const HEX = /^#[0-9a-f]{6}$/;

function readTokens() {
  const tokens = new Map();
  for (const [, name, value] of readFileSync(TOKENS, "utf8").matchAll(/(--color-[a-z-]+):\s*(#[0-9a-fA-F]{6});/g)) {
    tokens.set(name, value.toLowerCase());
  }
  return tokens;
}

function cells(line) {
  return line
    .split("|")
    .slice(1, -1)
    .map((cell) => cell.trim().replaceAll("`", "").replaceAll("**", ""));
}

function readTable() {
  const lines = readFileSync(DESIGN, "utf8").split("\n");
  const header = lines.findIndex((line) => line.startsWith("| Token | Value | Use | vs base"));
  if (header < 0) {
    throw new Error(`${DESIGN}: color table not found`);
  }
  const backgrounds = cells(lines[header]).slice(3).map((cell) => cell.match(/#[0-9a-f]{6}/)?.[0]);
  const rows = [];
  for (const line of lines.slice(header + 2)) {
    if (!line.startsWith("|")) break;
    const [token, value, , ...ratios] = cells(line);
    rows.push({ token, value: value.toLowerCase(), ratios });
  }
  return { backgrounds, rows };
}

function luminance(hex) {
  const channels = [1, 3, 5].map((start) => parseInt(hex.slice(start, start + 2), 16) / 255);
  const linear = channels.map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
}

function contrast(a, b) {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return ((light + 0.05) / (dark + 0.05)).toFixed(2);
}

function problemsOf(tokens, { backgrounds, rows }) {
  const problems = [];
  for (const { token, value, ratios } of rows) {
    if (tokens.get(token) !== value) problems.push(`${token}: ${DESIGN} has ${value}, ${TOKENS} has ${tokens.get(token)}`);
    ratios.forEach((ratio, i) => {
      if (ratio === "—" || !HEX.test(value)) return;
      const expected = contrast(value, backgrounds[i]);
      if (ratio !== expected) problems.push(`${token} vs ${backgrounds[i]}: table ${ratio}, computed ${expected}`);
    });
  }
  for (const token of tokens.keys()) {
    if (!rows.some((row) => row.token === token)) problems.push(`${token}: missing from the ${DESIGN} color table`);
  }
  return problems;
}

const problems = problemsOf(readTokens(), readTable());
for (const problem of problems) console.log(problem);
process.exit(problems.length === 0 ? 0 : 1);

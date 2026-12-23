export type DiagnosticTone = "error" | "warning" | "note" | "location" | "marker" | "plain";

const TONES: readonly (readonly [RegExp, DiagnosticTone])[] = [
  [/^(\S+:\d+:\d+: )?(fatal )?error(\[E\d+\])?:|^ERROR\b/, "error"],
  [/^(\S+:\d+:\d+: )?warning(\[[^\]]+\])?:|^WARNING\b/, "warning"],
  [/^(\S+:\d+:\d+: )?(note|help):|^\s*= (note|help):/, "note"],
  [/^\s*--> /, "location"],
  [/^[\s\d|:]*[\^~][\s^~-]*/, "marker"],
];

export function diagnosticTone(line: string): DiagnosticTone {
  return TONES.find(([pattern]) => pattern.test(line))?.[1] ?? "plain";
}

import { expect, test } from "vitest";

import { diagnosticTone, type DiagnosticTone } from "./diagnosticTone";

test.each<[string, DiagnosticTone]>([
  ["error[E0382]: borrow of moved value: `planets`", "error"],
  ["error: aborting due to 1 previous error", "error"],
  ["main.c:5:13: error: expected ';' after expression", "error"],
  ["ERROR TS2322: Type '~lib/string/String' is not assignable to type 'i32'.", "error"],
  ["warning: unused variable: `x`", "warning"],
  ["main.c:3:9: warning: unused variable 'x' [-Wunused-variable]", "warning"],
  ["   = note: move occurs because the value does not implement `Copy`", "note"],
  ["help: consider cloning the value", "note"],
  ["  --> main.rs:9:20", "location"],
  ["      |            ^^^^^^ value borrowed here after move", "marker"],
  ["    5 |     return x", "plain"],
  ["./main.go:4:2: declared and not used: x", "plain"],
  ['    printf("error: %d", 1);', "plain"],
  ["", "plain"],
])("tone of %j", (line, tone) => {
  expect(diagnosticTone(line)).toBe(tone);
});

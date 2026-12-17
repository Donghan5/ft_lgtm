import { expect, test } from "vitest";

import type { RunCall } from "../api/runApi";
import type { RunOutput } from "../api/runResponse";
import { elapsedLabel, runningSecondsLabel, statusOf } from "./resultStatus";

const RUN: RunOutput = { exitCode: 0, limit: null, trap: null, stdout: "", stderr: "", truncated: false };

test.each<[RunCall, string, string]>([
  [
    {
      kind: "response",
      response: {
        outcome: "success",
        run: RUN,
        share: { cid: "b", ipfsUrl: "http://x" },
        shortUrl: "http://lgtm.local/s/0aB9zZ4xYk",
      },
    },
    "success",
    "Success",
  ],
  [
    { kind: "response", response: { outcome: "partial_success", run: RUN, warning: "ipfs_upload_failed" } },
    "success",
    "Success",
  ],
  [
    { kind: "response", response: { outcome: "runtime_error", run: { ...RUN, limit: "time" } } },
    "error",
    "Time limit exceeded (5 s)",
  ],
  [
    { kind: "response", response: { outcome: "runtime_error", run: { ...RUN, limit: "memory" } } },
    "error",
    "Memory limit exceeded (10 MB)",
  ],
  [
    { kind: "response", response: { outcome: "runtime_error", run: { ...RUN, limit: "output" } } },
    "error",
    "Output limit exceeded (10 kB)",
  ],
  [
    { kind: "response", response: { outcome: "runtime_error", run: { ...RUN, trap: "unreachable" } } },
    "error",
    "Runtime error (trap: unreachable)",
  ],
  [
    { kind: "response", response: { outcome: "runtime_error", run: { ...RUN, exitCode: 3 } } },
    "error",
    "Runtime error (exit code 3)",
  ],
  [{ kind: "response", response: { outcome: "compile_error", diagnostics: "" } }, "error", "Compilation error"],
  [{ kind: "response", response: { outcome: "busy", message: "" } }, "error", "Service busy"],
  [{ kind: "response", response: { outcome: "invalid_request", message: "" } }, "error", "Invalid request"],
  [
    {
      kind: "response",
      response: { outcome: "internal_error", message: "", traceId: "4bf92f3577b34da6a3ce929d0e0e4736" },
    },
    "error",
    "Internal error",
  ],
  [{ kind: "timeout" }, "error", "No response within 50 s"],
  [{ kind: "network_error" }, "error", "Network error"],
  [{ kind: "unexpected_response", status: 502 }, "error", "Unexpected response (HTTP 502)"],
])("status of %j", (call, tone, label) => {
  expect(statusOf(call)).toEqual({ tone, label });
});

test("elapsed labels", () => {
  expect(elapsedLabel(1234)).toBe("1.2 s");
  expect(runningSecondsLabel(1999)).toBe("1 s");
});

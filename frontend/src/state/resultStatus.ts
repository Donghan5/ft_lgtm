import { REQUEST_TIMEOUT_MS, type RunCall } from "../api/runApi";
import type { Limit, RunOutput, RunResponse } from "../api/runResponse";

export type Tone = "success" | "error";

export interface Status {
  readonly tone: Tone;
  readonly label: string;
}

export const OUTPUT_CAP_LABEL = "10 kB";

const MS_PER_SECOND = 1000;

const LIMIT_LABELS: Readonly<Record<Limit, string>> = {
  time: "Time limit exceeded (5 s)",
  memory: "Memory limit exceeded (10 MB)",
  output: `Output limit exceeded (${OUTPUT_CAP_LABEL})`,
};

function failure(label: string): Status {
  return { tone: "error", label };
}

function runtimeErrorLabel(run: RunOutput): string {
  if (run.limit !== null) {
    return LIMIT_LABELS[run.limit];
  }
  if (run.trap !== null) {
    return `Runtime error (trap: ${run.trap})`;
  }
  return `Runtime error (exit code ${String(run.exitCode)})`;
}

function responseStatus(response: RunResponse): Status {
  switch (response.outcome) {
    case "success":
    case "partial_success":
      return { tone: "success", label: "Success" };
    case "runtime_error":
      return failure(runtimeErrorLabel(response.run));
    case "compile_error":
      return failure("Compilation error");
    case "invalid_request":
      return failure("Invalid request");
    case "busy":
      return failure("Service busy");
    case "internal_error":
      return failure("Internal error");
  }
}

export function statusOf(call: RunCall): Status {
  switch (call.kind) {
    case "response":
      return responseStatus(call.response);
    case "timeout":
      return failure(`No response within ${String(REQUEST_TIMEOUT_MS / MS_PER_SECOND)} s`);
    case "network_error":
      return failure("Network error");
    case "unexpected_response":
      return failure(`Unexpected response (HTTP ${String(call.status)})`);
  }
}

export function clientFailureHint(call: RunCall): string | null {
  switch (call.kind) {
    case "response":
      return null;
    case "timeout":
      return "The service did not answer in time. Try again.";
    case "network_error":
      return "The service could not be reached. Check the connection and try again.";
    case "unexpected_response":
      return "The service returned a response this page cannot read. Try again.";
  }
}

export function elapsedLabel(elapsedMs: number): string {
  return `${(elapsedMs / MS_PER_SECOND).toFixed(1)} s`;
}

export function runningSecondsLabel(elapsedMs: number): string {
  return `${String(Math.floor(elapsedMs / MS_PER_SECOND))} s`;
}

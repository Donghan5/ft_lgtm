export const OUTCOMES = [
  "success",
  "partial_success",
  "invalid_request",
  "busy",
  "compile_error",
  "runtime_error",
  "internal_error",
] as const;
export const LIMITS = ["time", "memory", "output"] as const;
export const WARNINGS = ["ipfs_upload_failed"] as const;

export type Outcome = (typeof OUTCOMES)[number];
export type Limit = (typeof LIMITS)[number];
export type Warning = (typeof WARNINGS)[number];

export interface RunOutput {
  readonly exitCode: number;
  readonly limit: Limit | null;
  readonly trap: string | null;
  readonly stdout: string;
  readonly stderr: string;
  readonly truncated: boolean;
}

export interface Share {
  readonly cid: string;
  readonly ipfsUrl: string;
}

export type RunResponse =
  | { readonly outcome: "success"; readonly run: RunOutput; readonly share: Share }
  | { readonly outcome: "partial_success"; readonly run: RunOutput; readonly warning: Warning }
  | { readonly outcome: "runtime_error"; readonly run: RunOutput }
  | { readonly outcome: "compile_error"; readonly diagnostics: string }
  | {
      readonly outcome: "invalid_request" | "busy" | "internal_error";
      readonly message: string;
      readonly traceId: string | null;
    };

type Fields = Readonly<Record<string, unknown>>;
type ErrorOutcome = "invalid_request" | "busy" | "internal_error";

const CID_PATTERN = /^b[a-z2-7]{20,}$/;

function asFields(value: unknown): Fields | null {
  return typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Fields) : null;
}

function oneOf<T extends string>(allowed: readonly T[], value: unknown): T | null {
  return allowed.find((candidate) => candidate === value) ?? null;
}

function stringOrNull(value: unknown): string | null | undefined {
  if (value === null || value === undefined) {
    return null;
  }
  return typeof value === "string" ? value : undefined;
}

function parseLimit(value: unknown): Limit | null | undefined {
  if (value === null || value === undefined) {
    return null;
  }
  return oneOf(LIMITS, value) ?? undefined;
}

function isExitCode(value: unknown): value is number {
  return typeof value === "number" && Number.isInteger(value);
}

function parseRunOutput(value: unknown): RunOutput | null {
  const fields = asFields(value);
  if (fields === null) {
    return null;
  }
  const { exit_code: exitCode, stdout, stderr, truncated } = fields;
  const limit = parseLimit(fields["limit"]);
  const trap = stringOrNull(fields["trap"]);
  if (limit === undefined || trap === undefined) {
    return null;
  }
  if (!isExitCode(exitCode) || typeof truncated !== "boolean") {
    return null;
  }
  if (typeof stdout !== "string" || typeof stderr !== "string") {
    return null;
  }
  return { exitCode, limit, trap, stdout, stderr, truncated };
}

const GATEWAY_ORIGINS: readonly string[] = ["http://ipfs.lgtm.local", "https://ipfs.lgtm.local"];

function isGatewayUrlOf(cid: string, value: string): boolean {
  try {
    const url = new URL(value);
    const onGateway = GATEWAY_ORIGINS.includes(url.origin) && url.username === "" && url.password === "";
    return onGateway && url.pathname === `/ipfs/${cid}` && url.search === "" && url.hash === "";
  } catch {
    return false;
  }
}

function completedNormally(run: RunOutput): boolean {
  return run.exitCode === 0 && run.limit === null && run.trap === null;
}

function parseCompletedRun(value: unknown): RunOutput | null {
  const run = parseRunOutput(value);
  return run !== null && completedNormally(run) ? run : null;
}

function parseShare(value: unknown): Share | null {
  const fields = asFields(value);
  const cid = fields?.["cid"];
  const ipfsUrl = fields?.["ipfs_url"];
  if (typeof cid !== "string" || typeof ipfsUrl !== "string" || !CID_PATTERN.test(cid)) {
    return null;
  }
  if (!isGatewayUrlOf(cid, ipfsUrl)) {
    return null;
  }
  return { cid, ipfsUrl };
}

function parseErrorResponse(outcome: ErrorOutcome, fields: Fields): RunResponse | null {
  const error = asFields(fields["error"]);
  const message = error?.["message"];
  const traceId = stringOrNull(error?.["trace_id"]);
  if (typeof message !== "string" || traceId === undefined) {
    return null;
  }
  return { outcome, message, traceId };
}

const BODY_PARSERS: Readonly<Record<Outcome, (fields: Fields) => RunResponse | null>> = {
  success: (fields) => {
    const run = parseCompletedRun(fields["run"]);
    const share = parseShare(fields["share"]);
    return run && share ? { outcome: "success", run, share } : null;
  },
  partial_success: (fields) => {
    const run = parseCompletedRun(fields["run"]);
    const warning = oneOf(WARNINGS, fields["warning"]);
    return run && warning ? { outcome: "partial_success", run, warning } : null;
  },
  runtime_error: (fields) => {
    const run = parseRunOutput(fields["run"]);
    return run && !completedNormally(run) ? { outcome: "runtime_error", run } : null;
  },
  compile_error: (fields) => {
    const diagnostics = asFields(fields["compile"])?.["diagnostics"];
    return typeof diagnostics === "string" ? { outcome: "compile_error", diagnostics } : null;
  },
  invalid_request: (fields) => parseErrorResponse("invalid_request", fields),
  busy: (fields) => parseErrorResponse("busy", fields),
  internal_error: (fields) => parseErrorResponse("internal_error", fields),
};

export function parseRunResponse(body: unknown): RunResponse | null {
  const fields = asFields(body);
  const outcome = oneOf(OUTCOMES, fields?.["outcome"]);
  if (fields === null || outcome === null) {
    return null;
  }
  return BODY_PARSERS[outcome](fields);
}

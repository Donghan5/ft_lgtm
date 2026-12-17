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
export const WARNINGS = ["ipfs_upload_failed", "short_url_unavailable"] as const;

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
  | { readonly outcome: "success"; readonly run: RunOutput; readonly share: Share; readonly shortUrl: string }
  | { readonly outcome: "partial_success"; readonly run: RunOutput; readonly warning: "ipfs_upload_failed" }
  | {
      readonly outcome: "partial_success";
      readonly run: RunOutput;
      readonly warning: "short_url_unavailable";
      readonly share: Share;
    }
  | { readonly outcome: "runtime_error"; readonly run: RunOutput }
  | { readonly outcome: "compile_error"; readonly diagnostics: string }
  | { readonly outcome: "invalid_request" | "busy"; readonly message: string }
  | { readonly outcome: "internal_error"; readonly message: string; readonly traceId: string };

type Fields = Readonly<Record<string, unknown>>;
type RejectionOutcome = "invalid_request" | "busy";

const CID_PATTERN = /^b[a-z2-7]{20,}$/;
const SHORT_URL_PATTERN = /^https?:\/\/lgtm\.local\/s\/[0-9A-Za-z]{10}$/;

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

function parseShortUrl(share: unknown): string | null {
  const shortUrl = asFields(share)?.["short_url"];
  return typeof shortUrl === "string" && SHORT_URL_PATTERN.test(shortUrl) ? shortUrl : null;
}

function parsePartialSuccess(fields: Fields): RunResponse | null {
  const run = parseCompletedRun(fields["run"]);
  const warning = oneOf(WARNINGS, fields["warning"]);
  if (run === null || warning === null) {
    return null;
  }
  if (warning === "ipfs_upload_failed") {
    return { outcome: "partial_success", run, warning };
  }
  const share = parseShare(fields["share"]);
  return share && { outcome: "partial_success", run, warning, share };
}

function errorMessage(fields: Fields): string | null {
  const message = asFields(fields["error"])?.["message"];
  return typeof message === "string" ? message : null;
}

function parseRejection(outcome: RejectionOutcome, fields: Fields): RunResponse | null {
  const message = errorMessage(fields);
  return message === null ? null : { outcome, message };
}

// The backend returns the trace ID with every internal error (rules/security.md S2).
function parseInternalError(fields: Fields): RunResponse | null {
  const message = errorMessage(fields);
  const traceId = asFields(fields["error"])?.["trace_id"];
  if (message === null || typeof traceId !== "string" || traceId === "") {
    return null;
  }
  return { outcome: "internal_error", message, traceId };
}

const BODY_PARSERS: Readonly<Record<Outcome, (fields: Fields) => RunResponse | null>> = {
  success: (fields) => {
    const run = parseCompletedRun(fields["run"]);
    const share = parseShare(fields["share"]);
    const shortUrl = parseShortUrl(fields["share"]);
    return run && share && shortUrl ? { outcome: "success", run, share, shortUrl } : null;
  },
  partial_success: parsePartialSuccess,
  runtime_error: (fields) => {
    const run = parseRunOutput(fields["run"]);
    return run && !completedNormally(run) ? { outcome: "runtime_error", run } : null;
  },
  compile_error: (fields) => {
    const diagnostics = asFields(fields["compile"])?.["diagnostics"];
    return typeof diagnostics === "string" ? { outcome: "compile_error", diagnostics } : null;
  },
  invalid_request: (fields) => parseRejection("invalid_request", fields),
  busy: (fields) => parseRejection("busy", fields),
  internal_error: parseInternalError,
};

export function parseRunResponse(body: unknown): RunResponse | null {
  const fields = asFields(body);
  const outcome = oneOf(OUTCOMES, fields?.["outcome"]);
  if (fields === null || outcome === null) {
    return null;
  }
  return BODY_PARSERS[outcome](fields);
}

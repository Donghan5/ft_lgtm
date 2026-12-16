import { parseRunResponse, type RunResponse } from "./runResponse";

export const REQUEST_TIMEOUT_MS = 50_000;

export const LANGUAGES = ["c", "rust", "go", "assemblyscript"] as const;

export type Language = (typeof LANGUAGES)[number];

export type RunCall =
  | { readonly kind: "response"; readonly response: RunResponse }
  | { readonly kind: "timeout" }
  | { readonly kind: "network_error" }
  | { readonly kind: "unexpected_response"; readonly status: number };

async function readJson(response: Response): Promise<unknown> {
  try {
    return (await response.json()) as unknown;
  } catch (error) {
    if (error instanceof SyntaxError) {
      return undefined;
    }
    throw error;
  }
}

async function postRun(source: string, language: Language): Promise<Response> {
  return fetch("/api/run", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ language, source }),
    signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
  });
}

function isTimeout(error: unknown): boolean {
  return error instanceof DOMException && error.name === "TimeoutError";
}

export async function requestRun(source: string, language: Language): Promise<RunCall> {
  try {
    const response = await postRun(source, language);
    const parsed = parseRunResponse(await readJson(response));
    return parsed ? { kind: "response", response: parsed } : { kind: "unexpected_response", status: response.status };
  } catch (error) {
    return isTimeout(error) ? { kind: "timeout" } : { kind: "network_error" };
  }
}

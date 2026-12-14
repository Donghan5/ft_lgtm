import { describe, expect, test } from "vitest";

import { parseRunResponse } from "./runResponse";

const CID = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi";
const RUN = { exit_code: 0, limit: null, trap: null, stdout: "hello, world\n", stderr: "", truncated: false };
const PARSED_RUN = { exitCode: 0, limit: null, trap: null, stdout: "hello, world\n", stderr: "", truncated: false };

describe("parseRunResponse accepts every outcome of application.md 3.3", () => {
  test.each([
    {
      body: { outcome: "success", run: RUN, share: { cid: CID, ipfs_url: `http://ipfs.lgtm.local/ipfs/${CID}` } },
      parsed: {
        outcome: "success",
        run: PARSED_RUN,
        share: { cid: CID, ipfsUrl: `http://ipfs.lgtm.local/ipfs/${CID}` },
      },
    },
    {
      body: { outcome: "partial_success", run: RUN, warning: "ipfs_upload_failed" },
      parsed: { outcome: "partial_success", run: PARSED_RUN, warning: "ipfs_upload_failed" },
    },
    {
      body: { outcome: "runtime_error", run: { ...RUN, exit_code: 137, limit: "time", truncated: true } },
      parsed: { outcome: "runtime_error", run: { ...PARSED_RUN, exitCode: 137, limit: "time", truncated: true } },
    },
    {
      body: { outcome: "runtime_error", run: { ...RUN, trap: "unreachable" } },
      parsed: { outcome: "runtime_error", run: { ...PARSED_RUN, trap: "unreachable" } },
    },
    {
      body: { outcome: "compile_error", compile: { diagnostics: "main.c:1:1: error" } },
      parsed: { outcome: "compile_error", diagnostics: "main.c:1:1: error" },
    },
    {
      body: { outcome: "busy", error: { message: "busy" } },
      parsed: { outcome: "busy", message: "busy" },
    },
    {
      body: { outcome: "internal_error", error: { message: "failed", trace_id: "4bf92f3577b34da6" } },
      parsed: { outcome: "internal_error", message: "failed", traceId: "4bf92f3577b34da6" },
    },
    {
      body: { outcome: "invalid_request", error: { message: "invalid" } },
      parsed: { outcome: "invalid_request", message: "invalid" },
    },
  ])("$body.outcome", ({ body, parsed }) => {
    expect(parseRunResponse(body)).toEqual(parsed);
  });
});

const OUTSIDE_THE_CONTRACT: readonly (readonly [string, unknown])[] = [
  ["not an object", "success"],
  ["null", null],
  ["array", [{ outcome: "success" }]],
  ["unknown outcome", { outcome: "queued" }],
  ["success without share", { outcome: "success", run: RUN }],
  ["share with a script URL", { outcome: "success", run: RUN, share: { cid: CID, ipfs_url: "javascript:alert(1)" } }],
  ["share with a malformed CID", { outcome: "success", run: RUN, share: { cid: "../x", ipfs_url: "http://a/b" } }],
  [
    "success with a limit",
    {
      outcome: "success",
      run: { ...RUN, limit: "time" },
      share: { cid: CID, ipfs_url: `http://ipfs.lgtm.local/ipfs/${CID}` },
    },
  ],
  [
    "partial success with a limit",
    { outcome: "partial_success", run: { ...RUN, limit: "time" }, warning: "ipfs_upload_failed" },
  ],
  [
    "partial success with a trap",
    { outcome: "partial_success", run: { ...RUN, trap: "unreachable" }, warning: "ipfs_upload_failed" },
  ],
  [
    "success with a non-zero exit code",
    {
      outcome: "success",
      run: { ...RUN, exit_code: 1 },
      share: { cid: CID, ipfs_url: `http://ipfs.lgtm.local/ipfs/${CID}` },
    },
  ],
  [
    "share URL to another path",
    { outcome: "success", run: RUN, share: { cid: CID, ipfs_url: "https://example.org/" } },
  ],
  [
    "share URL to another CID",
    {
      outcome: "success",
      run: RUN,
      share: { cid: CID, ipfs_url: "http://ipfs.lgtm.local/ipfs/bafyother000000000000000000" },
    },
  ],
  [
    "share URL on a foreign gateway",
    { outcome: "success", run: RUN, share: { cid: CID, ipfs_url: `https://example.org/ipfs/${CID}` } },
  ],
  [
    "share URL with credentials",
    { outcome: "success", run: RUN, share: { cid: CID, ipfs_url: `http://user:pw@ipfs.lgtm.local/ipfs/${CID}` } },
  ],
  ["runtime error for a normal exit", { outcome: "runtime_error", run: RUN }],
  ["unknown limit", { outcome: "runtime_error", run: { ...RUN, limit: "disk" } }],
  ["fractional exit code", { outcome: "runtime_error", run: { ...RUN, exit_code: 1.5 } }],
  ["stdout not a string", { outcome: "runtime_error", run: { ...RUN, stdout: 1 } }],
  ["unknown warning", { outcome: "partial_success", run: RUN, warning: "disk_full" }],
  ["compile error without diagnostics", { outcome: "compile_error", compile: {} }],
  ["error without message", { outcome: "busy", error: {} }],
  ["trace ID not a string", { outcome: "internal_error", error: { message: "x", trace_id: 1 } }],
  ["internal error without a trace ID", { outcome: "internal_error", error: { message: "x" } }],
  ["internal error with an empty trace ID", { outcome: "internal_error", error: { message: "x", trace_id: "" } }],
];

describe("parseRunResponse rejects bodies outside the contract", () => {
  test.each(OUTSIDE_THE_CONTRACT)("%s", (_name, body) => {
    expect(parseRunResponse(body)).toBeNull();
  });
});

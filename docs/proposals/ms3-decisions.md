# MS3 decision proposals

Prepared 2026-12-13 for the **D** items that block MS3 (`docs/milestones.md` §2, carried-over KSV-0125). Nothing here is
decided: each section gives options, trade-offs and a recommendation. After a decision, the value is recorded in the
specification named in the section and this file is deleted.

| # | Item | Recorded in | Recommendation |
|---|---|---|---|
| 1 | A3: request / response schema | `application.md` §3, §11 | JSON body below; diagnostics as raw text for now |
| 2 | A3: HTTP status codes | `application.md` §3.2 | 200 for every processed run; 4xx / 5xx only for request and service failures |
| 3 | A3 / S1: size caps | `application.md` §3, `rules/security.md` S1 | Source 64 KiB, body 512 KiB |
| 4 | Partial output on runtime failure | `application.md` §3.2 | Include it |
| 5 | A4: slot count | `application.md` §6 | 4, re-checked against `RLIMIT_NPROC` |
| 6 | Server and frontend timeouts | `application.md` §6.1 | Server write 40 s, frontend 50 s |
| 7 | KSV-0125 (untrusted registry) | `rules/security.md` §7 / §10 | Trusted-registry data file, not an exception |

A4's other values (verification bound, short ID length, retry limit) and A11 belong to bonus features and are not needed
for MS3.

## 1. Request and response schema (A3)

Constraints already fixed: response elements in `application.md` §3.2; S2 (what a response may carry); `DESIGN.md` §6
(limit kinds, exit code, separate stdout / stderr, truncation flag, diagnostics that do not preclude per-line markers).

Proposed request (`Content-Type: application/json`):

```json
{ "language": "c", "source": "#include <stdio.h>\n..." }
```

Proposed response (fields absent when they do not apply):

```json
{
  "outcome": "success",
  "run":     { "exit_code": 0, "limit": null, "trap": null,
               "stdout": "hello, world\n", "stderr": "", "truncated": false },
  "compile": { "diagnostics": "main.c:3:5: error: ..." },
  "share":   { "cid": "bafy...", "ipfs_url": "http://ipfs.lgtm.local/ipfs/bafy..." },
  "warning": "ipfs_upload_failed",
  "error":   { "message": "Internal error", "trace_id": "4bf9..." }
}
```

| Field | Values |
|---|---|
| `outcome` | `success`, `partial_success`, `invalid_request`, `busy`, `compile_error`, `runtime_error`, `internal_error` (one per row of §3.2; the two partial rows share `partial_success` and differ by `warning`) |
| `run.limit` | `time`, `memory`, `output` or `null`; set only with `runtime_error` |
| `run.trap` | Trap kind when the guest trapped for another reason, else `null` |
| `warning` | `ipfs_upload_failed`; `short_url_unavailable` once the bonus exists |

Choices inside this proposal:

| Question | Options | Recommendation |
|---|---|---|
| Diagnostics shape | (a) raw text; (b) raw text + parsed `[{line, column, severity, message}]` | (a). `DESIGN.md` §4 makes per-line markers a post-mandatory SHOULD; a `markers` field can be added later without breaking (a) |
| Non-UTF-8 guest output (JSON strings must be UTF-8; truncation at 10,240 bytes can also split a character) | (a) replace invalid bytes with U+FFFD; (b) base64 fields | (a): the frontend shows text only. The IPFS upload keeps the raw bytes |
| Unknown JSON fields | (a) reject; (b) ignore | (a) `DisallowUnknownFields`: a typo becomes `invalid_request` instead of being silently dropped |

## 2. HTTP status codes (A3)

| Outcome | Option A: transport status | Option B: semantic status |
|---|---|---|
| `success`, `partial_success` | 200 | 200 |
| `compile_error`, `runtime_error` | 200 | 422 |
| `invalid_request` | 400 (413 over the body cap, 415 wrong content type) | same |
| `busy` | 503 with `Retry-After: 1` | same |
| `internal_error` (including the 35 s request timeout) | 500 | same |

Recommendation: **A**. A compile or runtime error is a correct answer about the user's program, not a failed request.
OpenTelemetry HTTP server conventions mark only 5xx spans as errors, so with A the HTTP error rate on the dashboards
means "the service failed", while program results are counted by the execution counter (`observability.md` §2.2).
With B, every typo in user code would appear as a 4xx in HTTP metrics.

## 3. Size caps (S1)

S1 requires a body cap in `internal/httpapi` larger than a source cap in `internal/run`. JSON escaping can grow a
source up to 6 times (`\u0000` for one control byte), so a body cap of 6 × source + overhead accepts every source
under the source cap.

| Source cap | Body cap | Notes |
|---|---|---|
| 16 KiB | 128 KiB | Enough for exercises; a long sample with a table may hit it |
| **64 KiB** | **512 KiB** | Recommended. About 1,500 lines of C; every run is pinned on IPFS permanently (residual risk in `rules/security.md` §9), so a small cap bounds storage per run |
| 256 KiB | 2 MiB | Allows generated code; longer compile times eat into the 15 s budget |

## 4. Partial output on runtime failure

`application.md` §3.2 leaves open whether a runtime / resource-limit failure includes the output written before it.

| Option | For | Against |
|---|---|---|
| **Include** (recommended) | Output before a crash is the main debugging aid; `DESIGN.md` §6 already requires "Output truncated at 10 kB", which only makes sense if output is shown when the output limit stops the run | `DESIGN.md` §6 "Body: error details" for this row needs one more line: "and the output written before the failure" |
| Exclude | Simplest response | The output-limit case shows no output at all |

Either way, failed runs are not uploaded to IPFS (§3.2).

## 5. Slot count (A4)

Per slot, worst case: compiler `RLIMIT_DATA` 1 GiB plus the Wasm child 256 MB; compile CPU up to 15 s. The VM has
6 vCPU and 12 GB and also runs Mimir, Loki, Tempo, Grafana, the Collector and Kubo.

| Slots | Worst-case memory | For | Against |
|---|---:|---|---|
| 2 | ≈ 2.5 GiB | Safe margin | Evaluators running a few tabs see "service busy" quickly (admission wait is 0) |
| **4** | ≈ 5 GiB | Recommended: leaves 2 vCPU for the stack; A9 tested 12 concurrent guests within 5.3 s | Needs the `RLIMIT_NPROC` check below |
| 6 | ≈ 7.5 GiB | Fewest busy responses | Compiles compete with the observability stack; memory close to the VM size |

Condition: `RLIMIT_NPROC` (64) counts every process and thread of UID 10050, including the backend's own threads, and
was tested with sequential builds only (`docs/milestones.md` §3). The chosen count must be validated with that many
concurrent builds before it is treated as working. The backend memory limit (MS7, **D**) must cover slots × 1.25 GiB plus
the server itself.

## 6. Server and frontend timeouts (`application.md` §6.1)

Fixed: request handling 35 s, ingress 45 s. The rule is that each outer layer outlasts the inner one, so the most
specific error reaches the user.

| Timeout | Proposal | Reason |
|---|---:|---|
| Go `http.Server.ReadHeaderTimeout` | 5 s | Slowloris bound; not in §6.1 today |
| Go `http.Server.ReadTimeout` | 10 s | A 512 KiB body on the host-only network |
| Go `http.Server.WriteTimeout` | **40 s** | > 35 s so the handler's own internal-error response is written; < 45 s ingress |
| Go `http.Server.IdleTimeout` | 60 s | Keep-alive bound |
| Frontend request timeout | **50 s** | > 45 s ingress, so the browser receives the ingress or server response instead of aborting first (`DESIGN.md` §5) |

`WriteTimeout` does not cancel the handler; the 35 s request context does. Only `WriteTimeout` and the frontend value
are required by §6.1; the other three are proposed because the server needs them anyway.

## 7. KSV-0125: images from an untrusted registry

Trivy's rule trusts only GCR, ECR and ACR by default, so every Docker Hub image fails `trivy config` (`make scan`).
Checked in the VM (Trivy 0.77.0, 2026-12-13): the rule reads `data.ksv0125.trusted_registries`, set with
`trivy config --config-data <dir>`.

| Image in a manifest | Default | With `{"ksv0125":{"trusted_registries":["docker.io"]}}` |
|---|---|---|
| `docker.io/grafana/grafana:…` | Fails | Passes |
| `grafana/loki:…` (no registry) | Fails (`grafana` is read as the registry) | Fails |
| `quay.io/x/y:1` | Fails | Fails |

| Option | For | Against |
|---|---|---|
| **A. Trusted-registry data file** (recommended): `scripts/trivy-data/trusted-registries.json` with `docker.io`; `scan.sh` passes `--config-data`; manifests use fully qualified names | The check stays active and catches an image from any other registry; it also forces fully qualified names | One small data file; changing the trusted list later needs approval like any §7 rule |
| B. Ignore KSV-0125 (`.trivyignore`), recorded as an exception | No manifest convention | Removes the check entirely; a suppression of this kind needs an explicit human decision (`agent-workflow.md` §9) |
| C. Local registry mirror | Single trusted source | New workload and dependency for no security gain over digest pinning |

Limits of option A: the rule matches by suffix (`endswith`), so a registry such as `evil-docker.io` would also pass; an
image name without any `/` (e.g. `nginx:1.30`) is never checked. The SC1 digest check in `scan.sh` still applies to
every image. Needs approval because it changes a gate (`rules/security.md` §10).

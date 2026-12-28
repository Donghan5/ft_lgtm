# Observability Specification

Diagram: [`../architecture/observability-flow-chart.mmd`](../architecture/observability-flow-chart.mmd)
Related: [application.md](application.md) (operations being instrumented) ·
[infrastructure.md](infrastructure.md) (workloads, ports, RBAC, metric source deployment)

Status tags (**C** confirmed · **P** proposed · **V** requires technical validation · **D** deferred) are defined in
[application.md](application.md#status-legend).

## 1. Requirement coverage

| Subject requirement | Kind | Where specified |
|---|---|---|
| Grafana, Loki, Tempo, Mimir, OpenTelemetry Collector | Mandatory | §4, [infrastructure.md §3](infrastructure.md#3-workloads) |
| Metrics via OpenTelemetry Metrics API to Mimir | Mandatory | §2, §4 |
| Dashboard 1: successful, failed, total executions | Mandatory | §5.1 |
| Dashboard 2: trace duration over time, slowest, mean, longest | Mandatory | §5.2 |
| Spans: root HTTP, compilation, execution, IPFS upload | Mandatory | §3.1 |
| Traces via OpenTelemetry Tracing API to Tempo | Mandatory | §3, §4 |
| Traces indicate errors | Mandatory | §3.2 |
| Executed code identifiable in traces (CID, hash or snippet) | Mandatory | §3.4 |
| "Logs for this span" shows correlated logs | Mandatory | §6.2 |
| Clicking a duration data point opens the trace (exemplars) | Mandatory | §6.1 |
| Deep IPFS Integration | Bonus | §3.3 |
| Infrastructure Observability | Bonus | §5.3 |
| Performance Profiling | Bonus | §7 |

## 2. Metrics

### 2.1 Definitions

Status column: whether the metric exists. Unless stated otherwise, instrument types and per-metric label assignment
are **P** (labels must come from the allowed set in §2.3). Instrument names and units: §2.1.1.

| Metric | Instrument | Labels | Purpose | Status |
|---|---|---|---|---|
| `code_executions_total` | Counter | `status` (`success`, `failure`); `language` (C, 2026-12-16) | Dashboard 1 successful / failed / total executions (§2.2) and executions by language | C |
| `code_execution_rejections_total` | Counter | `reason`: `invalid_request`, `unsupported_language`, `source_too_large`, `busy` (C, 2026-12-14) | Requests rejected before execution (§2.2) | C (name, instrument) |
| Request duration | Histogram with exemplars | `language`, `status` (`success`, `failure`, `rejected`; C, 2026-12-14) | Measures the root span (`POST /api/run`) end to end. Dashboard 2 duration-over-time panel and exemplar entry point | C |
| Durations by language | Request duration histogram above | `language` | Bonus panel; measures the root span, so compilation and upload are included. No second histogram | C (2026-12-16) |
| Short URL generation (bonus) | Counter | `result` (`success`, `collision`: retries exhausted, `timeout`, `error`) | One per generation; panel of Dashboard 1. Retried collisions are on the span | C (2026-12-16) |
| Short URL resolution (bonus) | Counter | `result` (`found`, `not_found`, `invalid`, `error`) | Resolutions and redirect failures; panel of Dashboard 1 | C (2026-12-16) |
| Public provider discovery latency (content availability): `ipfs_provider_discovery_duration`, seconds | Histogram with exemplars | `result` (`success`, `timeout`, `error`, `skipped`) | p50 / p95 latency of successes, verifications by result (Deep IPFS bonus) | C; meaning (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |
| Execution slots in use | Up-down counter | — | Concurrency visibility | C |
| IPFS uploads | Counter | `result` (`success`, `failure`, `timeout`) | Upload failures, which never change the execution outcome (§2.2) | C (2026-12-14) |
| Cleanup failures | Counter `cleanup_failures` (`{failure}`) | `reason` (`workspace`, `kubo_response`, `short_url_store`, `verification_response`, `profile_pipe` (2026-12-25)) | [`rules/clean-code.md`](../../rules/clean-code.md) R6: logged and counted; no panel | Implementation detail (2026-12-14) |

#### 2.1.1 Instrument names and units

Status: **C** (human decision 2026-12-14). The OTel instrument name is set by the backend; the Collector's Prometheus remote
write adds the `_total` suffix to counters and the unit suffix to histograms. The semantic-convention name
`http.server.request.duration` is not used: its attributes (method, route, status code) are outside the label set of §2.3.

| Metric | OTel instrument | Unit | Stored in Mimir as |
|---|---|---|---|
| Executions | Counter `code_executions` | `{execution}` | `code_executions_total` |
| Rejections | Counter `code_execution_rejections` | `{request}` | `code_execution_rejections_total` |
| Request duration | Histogram `code_execution_request_duration`; bucket bounds 0.1, 0.25, 0.5, 1, 2, 3, 5, 7.5, 10, 15, 20, 30, 45 s | `s` | `code_execution_request_duration_seconds_*` |
| Execution slots in use | UpDownCounter `code_execution_slots_in_use` | `{slot}` | `code_execution_slots_in_use` |
| IPFS uploads | Counter `ipfs_uploads` | `{upload}` | `ipfs_uploads_total` |
| Short URL generations | Counter `short_url_generations` | `{generation}` | `short_url_generations_total` |
| Short URL resolutions | Counter `short_url_resolutions` | `{resolution}` | `short_url_resolutions_total` |
| Public provider discovery latency (bonus) | Histogram `ipfs_provider_discovery_duration`; bucket bounds 0.5, 1, 2, 5, 10, 20, 30, 60, 90, 120, 180 s | `s` | `ipfs_provider_discovery_duration_seconds_*` |

### 2.2 Execution counter policy

Single source for execution outcome classification. Execution outcomes are separate from HTTP request outcomes.
Outcome names refer to [application.md §3.2](application.md#32-post-apirun-response-semantics). Status of every rule in
this table: **C** (decision approved 2026-12-09).

| Rule |
|---|
| Only requests that pass input validation and admission control are eligible for execution counters |
| `status="success"`: compilation and WASI execution succeeded. Covers Success and both Partial success outcomes |
| `status="failure"`: compilation error, runtime / resource-limit error, or an internal failure after admission that prevents successful execution |
| Invalid request, unsupported language and service busy increment `code_execution_rejections_total` only, never `code_executions_total` |
| `code_executions_total` is incremented exactly once per admitted execution that reaches a terminal outcome |
| IPFS upload, short URL generation, profiling and availability verification failures do not change an otherwise successful execution; each is tracked independently (short URL, verification and IPFS upload: §2.1, IPFS upload with the `ipfs_uploads` counter and the span error status, 2026-12-14; profiling: status attribute of the execution span and a warning log, no metric, human decision 2026-12-22) |
| HTTP status codes do not determine execution outcomes |
| Total executions = `success` + `failure`. A successful execution does not imply that mandatory services or optional features worked |

Duration aggregation:

| Rule | Status |
|---|---|
| Duration-over-time panel shows trace (root span) duration | C (subject: "trace duration over time") |
| Interval measured by mean, longest and slowest execution panels: the root span, like the duration-over-time panel | C (2026-12-14) |
| Mean and longest duration are computed over the same execution population as Dashboard 1 | P |
| Percentiles (p50 / p95) computed from histograms, not from averaged gauges | C |

### 2.3 Cardinality policy

| Rule | Status |
|---|---|
| Allowed metric labels of `source=application` series: `language`, `status`, `result`, `reason`, `source` (bounded value sets only) | C (scoped to `source=application` on 2026-12-17) |
| Allowed metric labels of `source=infrastructure` series: `source`; object identity `namespace`, `pod`, `container`, `node`, `deployment`; only where a series needs them, `cpu`, `mode`, `phase`, `condition`; `job` with the three scrape job names `node-exporter`, `kube-state-metrics`,
`kubelet-cadvisor` (2026-12-18). `kube_deployment_status_condition` keeps only its `status="true"` series, without the
`status` label (2026-12-18). Every other source label is dropped before storage, including arbitrary Kubernetes labels and annotations, UIDs, container IDs and image IDs. A `pod` name changes with each replacement, so these series grow with the number of deployments within the retention period | C (human decision 2026-12-17) |
| Never a metric label, whatever the source: source code, source hash, CID, trace ID, short ID, execution ID | C |
| Never a Loki indexed label: source code, source hash, CID, trace ID | C |
| `source` label added by the collector: `application` or `infrastructure` | C |
| Infrastructure series pass an allow-list before storage: `up`, `node_cpu_seconds_total`, `node_memory_MemTotal_bytes`, `node_memory_MemAvailable_bytes`, `container_cpu_usage_seconds_total`, `container_memory_working_set_bytes`, `container_start_time_seconds`, `kube_pod_container_status_restarts_total`, `kube_pod_status_phase`, `kube_pod_status_ready`, `kube_deployment_spec_replicas`, `kube_deployment_status_replicas_available`, `kube_deployment_status_condition`, nothing else. The `scrape_*` series of each target, the pod-level cAdvisor series (`container` empty or `POD`) and `target_info` are dropped too | C; contents C (human decision 2026-12-18, `docs/milestones.md` §5.3 DEC-02) |

## 3. Traces

### 3.1 Span hierarchy

```text
POST /api/run                       root span (HTTP request)
├── compilation                     child of root
├── execution (WASI)                child of root
├── ipfs upload                     child of root; context propagated to Kubo
│   └── Kubo internal spans         add / pin / blockstore (service ipfs)
└── short url generation            child of root

GET /s/<short_id>                   separate root span

availability verification           separate trace, span link → ipfs upload span
└── provider discovery              child; context propagated to verification peer
    └── verification peer spans     routing (service verification-peer)
```

The four mandatory spans (root, compilation, execution, IPFS upload) are **C**. Span names (C, 2026-12-14): `POST /api/run`
(HTTP convention `{method} {route}`), `compilation`, `execution`, `ipfs.upload`; with short URLs `short_url.generation` and the
root span `GET /s/{short_id}` (2026-12-16); with Deep IPFS the root `ipfs.verification` and its child
`ipfs.provider_discovery` (human decision 2026-12-19, `docs/milestones.md` §5.4). The server span is created in
`internal/httpapi` without `otelhttp`, so `client.address` and `user_agent.original` are never set (§3.4).

### 3.2 Span attributes

| Span | Attributes | Status |
|---|---|---|
| Root (`POST /api/run`) | `language` (bounded) | C |
| Code identification (§3.4) | `source.hash`, `language`; `ipfs.cid` after a successful upload | C; carried by the stage spans (compilation, execution, `ipfs.upload` for `ipfs.cid`), not the root span (C, 2026-12-14) |
| Compilation | `language` | C |
| Short URL generation | `result`, `short_url.collisions`; `short_url.id` after a success; `source.hash` and `language` as every stage | C (2026-12-16) |
| `GET /s/<short_id>` | `result`: found / not_found / invalid / error; `short_url.id` unless invalid. One log record, event `resolution` | C (2026-12-16) |
| `ipfs.verification`, `ipfs.provider_discovery` (bonus) | `ipfs.cid`; one span link from the root to the run's `ipfs.upload` span; error status on both on a timeout or an error. One log record at the end of `ipfs.provider_discovery`, none for `ipfs.verification`; a skipped verification has no span and writes one warning in the run's `ipfs.upload` span (§6.2) | C (human decision 2026-12-19; log records 2026-12-21; `docs/milestones.md` §5.4) |
| Execution, profiling (bonus) | `profile.*`, §7 | C (human decision 2026-12-22); PF1–PF6 pass in the product (2026-12-23) |
| Any failing span | Error status set on the span where the failure occurs. The root span follows the HTTP server convention: error status only for a 5xx response (internal error), as in [application.md §3.2](application.md#32-post-apirun-response-semantics); it carries `run.outcome` so every failing run is searchable (C, 2026-12-14) | C (subject) |

Source hash, CID and short ID are allowed as span attributes; §2.3 restricts metric and Loki index labels only.

### 3.4 Source code identification

Status of every rule: **C** (decision approved 2026-12-09).

| Rule |
|---|
| Primary identifier: SHA-256 hash of the validated source code, computed before compilation → `source.hash` |
| `ipfs.cid` is an additional content identifier, recorded only after a successful IPFS upload |
| `source.hash` is recorded even when compilation, execution or IPFS upload fails; it identifies the code when no CID exists |
| Raw source code and code snippets are never recorded in telemetry. This includes compiler diagnostics (they quote source lines) and guest stdout / stderr; only sizes, truncation flag, exit code and outcome are recorded (2026-12-09). Exception (bonus, human decision 2026-12-22): at most five function names in `profile.hot_functions` and at most three call paths of at most eight function names in `profile.hot_paths`, bounded as in §7 |
| Client IP and User-Agent are not recorded; HTTP instrumentation defaults `client.address` and `user_agent.original` are removed (2026-12-09) |
| Individual execution requests are distinguished by trace ID, not by `source.hash` (identical code yields the same hash) |

### 3.3 Deep IPFS Integration

| Item | Specification | Status |
|---|---|---|
| Propagation to IPFS node | W3C `traceparent` sent with the upload RPC | C (design) |
| Propagation to verification peer | W3C `traceparent` from the provider discovery span sent with each discovery RPC | C (design; human decision 2026-12-19) |
| Kubo accepts incoming trace context on RPC | Kubo v0.43.2: the RPC handler is wrapped by `otelhttp` with the `autoprop` propagator | C (DI1–DI3 pass with Kubo v0.43.2, 2026-12-19; status approved by the human) |
| Kubo exports internal spans via OTLP | Kubo v0.43.2 with the settings below | C (DI1–DI3 pass with Kubo v0.43.2, 2026-12-19; status approved by the human) |
| Which Kubo spans exist (add, pin, blockstore, routing, retrieval) | Inventory in [`docs/poc/deep-ipfs.md`](../poc/deep-ipfs.md) (DI3); no span for providing a new CID | C (DI1–DI3 pass with Kubo v0.43.2, 2026-12-19; status approved by the human) |
| Public provider discovery latency (not retrieval or global propagation time: `rules/testing.md` DI5) | Measured by availability verification ([application.md §8.2](application.md#82-content-availability-verification)) | C (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`; DI4–DI5 pass on the development network 2026-12-19 and on the school network 2026-12-21) |
| Kubo trace settings | `OTEL_TRACES_EXPORTER=otlp`, `OTEL_EXPORTER_OTLP_PROTOCOL=grpc` (the Kubo default is `http/protobuf`), `OTEL_TRACES_SAMPLER=parentbased_always_off` (keeps spans under a sampled application parent and drops Kubo's own background traces) | C (2026-12-19) |

Validated 2026-12-19 (DI1–DI5, `docs/validation.md` §3). Before that, application traces showed only application-side IPFS spans; Kubo spans were not presented as a
confirmed capability.
Validation gate (PoC required): [`rules/testing.md` §6.1](../../rules/testing.md#61-deep-ipfs-integration-pinned-kubo-version-judged-from-tempo).

## 4. Collector pipelines and transport

| Signal | Producer → Collector | Receiver | Processor | Exporter → Backend | Status |
|---|---|---|---|---|---|
| Traces | Backend SDK: OTLP | OTLP | Traces processor | OTLP → Tempo | C |
| Traces (Kubo) | IPFS node and verification peer: OTLP gRPC, parent-based sampling | `otlp/ipfs` (4319), `otlp/verification-peer` (4320), traces only | `resource` sets `service.name` to `ipfs` or `verification-peer` (Kubo reports `Kubo` for both) | OTLP → Tempo | C (2026-12-19, §3.3) |
| Logs | Backend SDK: OTLP | OTLP | Logs processor | OTLP HTTP → Loki | C |
| Application metrics | Backend SDK: OTLP | OTLP | Metrics processor (`source=application`) | Remote write → Mimir | C |
| Infrastructure metrics (bonus) | Node Exporter, kube-state-metrics, Kubelet / cAdvisor: scrape every 15 s (2026-12-18, DEC-08) | Prometheus (Kubernetes service discovery, allow-listed series) | Metrics processor (`source=infrastructure`) | Remote write → Mimir | C |
| Exemplars | Attached to application histograms | OTLP | Metrics processor | Remote write → Mimir (exemplar storage) | C; end-to-end support confirmed (O4, 2026-12-11) |

OTLP transport (C, 2026-12-14): gRPC from the backend to the Collector Service on port 4317 (ClusterIP). Processors:
`memory_limiter`, then batching. **V**: whether exporter-side batching replaces the `batch` processor, which logs a
deprecation warning in 0.167.0 (§6.1.1). PoC 2026-12-14 ([`../poc/collector-batching.md`](../poc/collector-batching.md)): `sending_queue.batch`
on the exporter is accepted and starts without the warning; delivery through it is not yet measured. Proposal (**P**):
switch the three exporters to it after delivery is checked in the cluster.
Scrape endpoints and RBAC: [infrastructure.md §7–8](infrastructure.md#8-infrastructure-metric-sources-bonus).

## 5. Dashboards

Grafana is reached at `grafana.lgtm.local`. Data sources: Mimir (PromQL), Tempo (TraceQL), Loki (LogQL). Dashboard JSON lives in `dashboards/`; provisioning (C, 2026-12-14): a kustomize ConfigMap generated from
`dashboards/*.json`, loaded by Grafana file provisioning (deployed with MS7).

Metric panels take their data source from the dashboard variable `metrics` (*Metrics source*), which lists every Grafana data source of
type `prometheus` and defaults to Mimir (C, human decision 2026-12-23). A Prometheus server that holds the same metric names and labels can
thus be selected without changing a dashboard. None is deployed, so this is **V** for a real Prometheus; Mimir stays the metrics store.

### 5.1 Metrics dashboard (mandatory)

| Panel | Source | Status |
|---|---|---|
| Successful executions | Mimir | C |
| Failed executions | Mimir | C |
| Total executions | Mimir | C |
| Executions by language; mean request duration by language | Mimir | C (bonus; implemented 2026-12-16) |
| Short URL generations; short URL resolutions (by `result`, two panels) | Mimir | C (bonus; implemented 2026-12-16) |
| Public provider discovery latency p50 / p95 of successes, exemplars → verification trace; verifications by result (`success`, `timeout`, `error`, `skipped`) | Mimir | C (bonus; two panels, human decision 2026-12-19, `docs/milestones.md` §5.4) |

The three mandatory panels are time series of the cumulative counters since the backend started: green, red and purple,
as in the subject's reference image (C, 2026-12-15).

Added on 2026-12-23 (human decision, `docs/milestones.md` §6.2), from the existing telemetry only. Status: C.

| Panel | Source |
|---|---|
| Success rate, since the backend started; executions per minute by status | Mimir: `code_executions_total` |
| Execution duration distribution | Mimir: buckets of `code_execution_request_duration`, `status!="rejected"` |
| Backend logs | Loki: `service_name="backend"` |

Execution slots in use and execution rejections are defined metrics (§2.1) without an assigned panel.

### 5.2 Traces dashboard (mandatory)

| Panel | Requirement | Status |
|---|---|---|
| Execution duration over time | Data points open the trace via exemplars (§6.1) | C |
| Slowest executions | Show the slowest executions; one trace link per entry (C, human decision 2026-12-25) | C |
| Mean execution duration | — | C |
| Longest execution duration | — | C |

Sources (C, 2026-12-14); every panel measures the root span (§2.2):

| Panel | Source |
|---|---|
| Execution duration over time | Mimir: p50 / p95 of `code_execution_request_duration`, with exemplars |
| Mean execution duration | Mimir: `sum / count` of the same histogram, `status!="rejected"` |
| Slowest executions | Tempo: TraceQL search of root spans sorted by duration, one trace link per row |
| Longest execution duration | Tempo: the maximum duration of the same search, as one number; a histogram cannot give an exact maximum. Its trace is the first row of the slowest executions (C, 2026-12-15) |

Added on 2026-12-23 (human decision, `docs/milestones.md` §6.2). Status: C. p99 next to p50 and p95; *Failed executions* and
*Latest executions*: the 20 newest root spans with outcome, language, duration and a trace link, from Tempo. *Failed executions* selects by the
outcome of the request, so it also lists an internal error after a successful run, which `code_executions_total` counts as `success`.

Tempo returns the first matches it finds, not the slowest or newest, so its panels are exact up to their search limit of
5000 executions in the time range.

### 5.3 Infrastructure dashboard (bonus)

| Panel | Source metrics |
|---|---|
| Pod and container restarts | kube-state-metrics (`kube_pod_container_status_restarts_total`, 2026-12-18) |
| Node CPU and memory usage | Node Exporter |
| Container resource usage | Kubelet / cAdvisor |
| Deployment desired vs available replicas | kube-state-metrics |
| Kubernetes object health | kube-state-metrics: pod Ready and phase first, Deployment conditions as a supplement (2026-12-18) |

Status: C.

Implemented in `dashboards/infrastructure.json` (2026-12-18): node CPU and memory as a time series per node; object
health as a stat panel with pods by phase, Running pods that are not Ready and Deployments whose `Available` condition
does not hold; container usage, desired and available replicas, and restarts as tables at the end of the time range.
`make check` evaluates every query of the dashboard and fails when one returns no series.

### 5.4 Profiling dashboard (bonus)

| Panel | Source |
|---|---|
| Recent runs | Tempo: TraceQL search of `execution` spans with a profile (§7), newest first: language, CPU time, hot functions, memory, allocations, and a link to the span |
| Hot paths of the runs with the most CPU time | The same search, ten runs by `profile.cpu_time_us`, against the 5 s limit, with their hot call paths |
| Most memory | The same search, ten runs by `profile.memory.peak_bytes`, against the 10 MB limit |

Status: C (human decision 2026-12-22). Exact up to 5000 executions in the time range, as in §5.2. `make check` sends the query
through Grafana as the dashboard does and fails when no run fills every column.

## 6. Logs and cross-signal correlation

### 6.1 Exemplars

| Link | Mechanism | Status |
|---|---|---|
| Duration graph point → trace | Exemplar carrying trace ID on the request duration histogram | C; end-to-end path confirmed (O4, 2026-12-11) |
| Discovery latency point → verification trace (Deep IPFS bonus) | Exemplar on the provider discovery latency histogram | C |

#### 6.1.1 O4 PoC observations (2026-12-11)

Results: [`../poc/exemplars.md`](../poc/exemplars.md) (code removed 2026-12-15, TS22). Versions: Mimir 3.2.7, Tempo 3.1.2, Loki 3.7.11, OpenTelemetry Collector contrib 0.167.0,
Grafana 13.4.0, OTel Go SDK 1.48.0, Go 1.27, k3s v1.37.3, project VM. The app simulates compile and run timings; it does
not compile or execute code.

| Item | Observation |
|---|---|
| Graph point → trace | A point on the p95 duration panel opens the request trace in Tempo |
| Trace → logs | The span's log link shows the request logs; Grafana 13.4.0 labels it "Related logs", not "Logs for this span" |
| Error status | The failed span and the root span carry an error status |
| First request | A new counter has no `rate()` value, so the p95 line was empty; the query falls back to the cumulative value, which shows a cumulative p95 while there are no requests |
| Axis | Without a fixed range a slow point outside it is drawn at the top; the axis starts at 0–5 s |
| Point count | Only some requests become points (SDK reservoir sampling and Grafana thinning) |
| Percentile line | Estimated from histogram bucket bounds; exact values come from the points and traces |
| Collector | The `batch` processor logs a deprecation warning in 0.167.0 |
| Security posture | Re-run with K1 on the app and N1–N3 policies: data path unchanged; blocked connections end in connection refused |
| Not covered | Browser clicks were not repeated after the policy re-run; only one p95 panel was built, while the subject requires points on every duration graph |

### 6.2 Structured logging

| Rule | Status |
|---|---|
| Backend logs are structured and emitted through the OpenTelemetry SDK | C |
| Every log record emitted inside a span carries trace ID and span ID | C |
| Trace → "Logs for this span" in Grafana resolves via trace ID / span ID to Loki | C |
| Log fields beyond trace and span IDs: `event`, `outcome`, `language`, `source.hash`, `ipfs.cid`, stage durations (ms), output sizes, `exit_code`, `limit`, error kind. One record at the end of each stage and one at the end of each request. Provider discovery (bonus) is a stage: `event`, `ipfs.cid`, duration and, on a timeout or an error, the error kind; a skipped verification records `ipfs.cid` and `reason` (2026-12-21). A lost profile (bonus) writes one warning without `event` in the `execution` span (2026-12-22). Never source code, diagnostics, stdout / stderr, client IP or User-Agent ([`rules/security.md`](../../rules/security.md) X5, X6) | C (2026-12-14) |
| Loki index labels: `service_name` only; every other attribute is structured metadata | C (2026-12-14) |

### 6.3 Trace → profile (bonus)

Trace details → execution span → `profile.*` attributes (§7), and the dashboard of §5.4. No separate profile store and no flame graph (human decision 2026-12-22).

## 7. Profiling

Bonus. Design: **C** (human decision 2026-12-22, `docs/milestones.md` §6.1); PF1–PF6 pass in the product (2026-12-23,
[`rules/testing.md` §6.2](../../rules/testing.md#62-performance-profiling-pinned-wasmtime-version)). Lifecycle and
failure isolation: [application.md §10](application.md#10-profiling-lifecycle-bonus). The profile is a set of attributes of
the `execution` span, sent over the existing OTLP path to Tempo. No Pyroscope, no flame graph, no host profiling.

| Attribute | Meaning | Languages |
|---|---|---|
| `profile.status` | `complete`; `truncated`: sampling stopped at its memory bound; `unavailable`: the profile was lost, no other `profile.*` attribute is set. Absent when profiling is off and for a module refused at instantiation | All |
| `profile.cpu_time_us` | CPU time of the thread that runs the guest, from before instantiation to its end, in whole microseconds: Tempo finds a decimal value only with a decimal number in the query (PoC) | All |
| `profile.samples` | Number of stack samples, one every 10 ms. 0 for a program too short for a sample | All |
| `profile.hot_functions` | One string: at most five function names with their share of the samples in which they ran themselves, highest first, ties by name (`fold 55%, mix 45%`). Not a list: one list value makes Grafana's Tempo plugin fail the whole span table (`grafana-tempo-datasource` issue 315). Absent without a sample | All; names in Go, Rust and AssemblyScript C (human decision 2026-12-23). AssemblyScript inlines more, so its `~start` (the top-level code) leads more often |
| `profile.hot_paths` | One string: at most three call paths with their share of the samples, highest first (`main → fold 55%; main → mix 45%`). A path runs from the program's main function, or from the entry point for code outside it, to the function that ran. A function that calls itself appears once; a path of more than eight functions keeps the innermost eight after `…` (2026-12-22). Absent without a sample | All |
| `profile.memory.initial_bytes`, `profile.memory.peak_bytes`, `profile.memory.grown_bytes` | Size of the linear memory after instantiation, at the end (it never shrinks) and the difference. Moves in steps of 64 KiB | All |
| `profile.allocations.count`, `profile.allocations.requested_bytes` | Allocations made through the language's allocator, freed ones included; `realloc` counts as one of its new size | C, Rust, AssemblyScript. Go: absent (§6.2 PF4) |

| Rule |
|---|
| Function names and allocation counters come from the guest and are untrusted: a guest can forge them, for its own run only. The host checks every address and index it reads |
| A function name is cut to 64 characters, characters outside printable ASCII are replaced, the crate hash that rustc adds is removed, and the names that clang gives to `main` are shown as `main`. Functions with the same resulting name are counted together |
| `profile.*` values are never a metric label or a Loki index label (§2.3), and the raw profile is never stored or logged |
| Optimised builds inline small functions into their caller and remove useless allocations; the profile shows the program that ran |

## 8. Telemetry failure isolation

| Rule | Status |
|---|---|
| Profiling never fails an execution; its failure is a status attribute and a warning log | C (human decision 2026-12-22) — [application.md §10](application.md#10-profiling-lifecycle-bonus) |
| Availability verification failure never changes the execution result | C — [application.md §8.2](application.md#82-content-availability-verification) |
| Trace, metric and log export failures must not fail or delay API responses: the SDK exports through batch processors and a periodic reader, drops on a full queue, export timeout 10 s, shutdown flush bounded at 5 s | C (2026-12-14) |
| Collector or backend unavailability: the Collector applies `memory_limiter`, retries, then drops | C (2026-12-14) |

## 9. Open questions

| # | Question | Status |
|---|---|---|
| O1 | Outcome classification for successful / failed / total counters | Resolved → §2.2 |
| O2 | Code identifier for executions without a CID (same as [application.md A5](application.md#11-open-questions)) | Resolved → §3.4 |
| O3 | Kubo trace-context acceptance and span export | Resolved → §3.3 (DI1–DI5 pass with Kubo v0.43.2, 2026-12-19) |
| O4 | End-to-end exemplar path (SDK → collector → Mimir → Grafana) | C: resolved → works as designed (§6.1, 2026-12-11) |
| O5 | Profiling format, push protocol, span-ID tagging and Grafana linkage | Closed (human decision 2026-12-22): attributes of the execution span, no Pyroscope (§7) |
| O6 | Telemetry export failure policy for traces, metrics, logs | C: resolved → §8 (2026-12-14) |

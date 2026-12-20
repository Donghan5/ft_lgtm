# Infrastructure Specification

Diagram: [`../architecture/infrastructure-flow-chart.mmd`](../architecture/infrastructure-flow-chart.mmd)
Related: [application.md](application.md) (request flow, sandbox, short URLs) ·
[observability.md](observability.md) (telemetry pipelines, dashboards)

Status tags (**C** confirmed · **P** proposed · **V** requires technical validation · **D** deferred) are defined in
[application.md](application.md#status-legend).

## 1. Requirement coverage

| Subject requirement | Kind | Where specified |
|---|---|---|
| Everything runs inside one virtual machine; no cloud services | Mandatory | §2 |
| Local Kubernetes cluster (minikube, kind, k3d, …) | Mandatory | §2 |
| Makefile installs required packages and deploys everything on a fresh VM | Mandatory | §10 |
| `lgtm.local`, `grafana.lgtm.local`, `ipfs.lgtm.local` | Mandatory | §4 |
| Grafana, Loki, Tempo, Mimir (or equivalents), OpenTelemetry Collector or Alloy | Mandatory | §3 |
| Kubernetes manifests and configuration in the repository (`k8s/`) | Mandatory | §10 |
| Infrastructure Observability (cluster dashboard) | Bonus | §8 and [observability.md §5.3](observability.md#53-infrastructure-dashboard-bonus) |
| IPFS reachable from the public network | Mandatory | §6 |
| README.md with the required first line and sections | Mandatory | §10 |

## 2. VM and cluster

| Item | Specification | Status |
|---|---|---|
| Host | Single virtual machine; all tools and services run inside it | C |
| VM definition | `Vagrantfile` at the repository root (VirtualBox, `bento/ubuntu-24.04` pinned, 6 vCPU, 8 GB (12 GB until 2026-12-14. VirtualBox keeps every page the guest has touched, so the VM ends up holding its full size on the 15.3 GiB host. Measured on a 10 GB VM, 2026-12-14: about 2.2 GB used under 4 concurrent requests, backend peak 133 MB; 8 GB also covers the backend worst case of 4 builds at their memory cap, about 5 GB), NAT + host-only `192.168.56.10`); packages and deployment belong to `make`, except `make` itself (shell provisioner) | C (2026-12-10; provisioner 2026-12-12; 8 GB 2026-12-14) |
| Cluster | Local Kubernetes cluster inside the VM; distribution k3s | C (2026-12-09) |
| Name resolution | Local DNS / hosts entries map the three hostnames to the ingress. `make` adds them to the VM's `/etc/hosts` (host-only address `192.168.56.10`); setting up the host machine is documented in the README | C; mechanism C (2026-12-12) |
| `make` on a fresh VM | The base box has no `make`; the `Vagrantfile` shell provisioner installs it on `vagrant up` | C (2026-12-12) |
| `make` on the host | The host may have no root (42 school computers, 2026-12-14). Outside `/vagrant` every target except `browser` runs `vagrant up`, then the same target inside the VM through `vagrant ssh`; nothing is installed on the host | C (human decision 2026-12-14) |
| Cloud services | None | C |

## 3. Workloads

| Workload | Kind | Contents | Constraints | Status |
|---|---|---|---|---|
| Frontend | Deployment | Static web server | — | C |
| Backend | Deployment, **single replica** | API server with execution semaphore; temporary workspace; isolated compiler process; WASI runtime; SQLite short URL store (bonus); availability verifier (bounded background worker, Deep IPFS bonus) | Single replica. Dependents: SQLite file on one PVC; process-local execution semaphore | C |
| IPFS node | Kubo workload | IPFS repository on PVC; OTLP span export ([observability.md §3.3](observability.md#33-deep-ipfs-integration)) | — | C; Deployment, 1 replica, `Recreate` (2026-12-14) |
| Verification peer | Kubo workload | Independent Kubo peer, ephemeral repository; OTLP span export | See §6. Exists only for the Deep IPFS bonus (2026-12-09) | C; Deployment, 1 replica, requests 100m / 128 Mi, limits 500m / 512 Mi (human decision 2026-12-19, `docs/milestones.md` §5.4) |
| OpenTelemetry Collector | Workload | OTLP receiver, Prometheus receiver | See [observability.md §4](observability.md#4-collector-pipelines-and-transport) | C; Deployment, 1 replica (2026-12-14) |
| Mimir, Loki, Tempo | Workloads | Metrics, logs, traces backends | Monolithic single binary each (Mimir and Loki `-target=all`), filesystem storage, replication factor 1; retention 7 days (§5) | C; Deployment, 1 replica, `Recreate` (2026-12-14) |
| Grafana | Workload | Dashboards and data sources | — | C; Deployment, 1 replica (2026-12-14) |
| Pyroscope | Workload | Profile backend, PVC | Exists only for the profiling bonus | **P**; workload kind **D** |
| Node Exporter (bonus) | DaemonSet | Host metrics, read-only host mounts | — | C |
| kube-state-metrics (bonus) | Deployment | Object state metrics | List / watch via Kubernetes API server | C |

Manifest form (C, 2026-12-14): plain manifests under `k8s/`, applied with `kubectl apply -k`; no Helm. A single-replica
workload with a `ReadWriteOnce` PVC or a `hostPort` uses the `Recreate` strategy so two pods never overlap; the backend
uses it for the single-replica constraint. StatefulSets are not used.

Upstream equivalents (Prometheus for Mimir, Jaeger for Tempo, Alloy for the collector) are allowed by the subject;
the architecture selects Mimir, Loki, Tempo and the OpenTelemetry Collector.

### 3.1 Images and runtimes

Approved 2026-12-12 (C). Images are pinned by tag and digest ([`rules/security.md`](../../rules/security.md) SC1); an
upgrade needs approval and a new known-vulnerability lookup (SC4).

| Use | Image or runtime | Digest | License |
|---|---|---|---|
| Frontend build stage; frontend lint and tests (`make tools`) | Node.js 26.15.0 (LTS until 2029-04-30); `node:26.15.0-trixie-slim` | `sha256:d1bc497dd8ceb2b022365a924f667bca16d1cfe64079911ede70f426a8346818` | MIT |
| Frontend runtime | `nginx:1.30.9-alpine` (2026-12-13; replaces `nginxinc/nginx-unprivileged`, which had no build after 2026-10-19). The image runs as root on port 80 by default; for K1 our `nginx.conf` listens on 8080 with `pid` and temp paths under an emptyDir. The image's `nginx` user is UID 101; the pod runs as UID 10101 so Trivy KSV-0020 / KSV-0021 (UID / GID ≤ 10000) pass (2026-12-14; Kubo runs as 10100 and Grafana as 10472 for the same reason, to be confirmed by the first deployment) | `sha256:f4d899d80aace5e118306956588eb256be0a1bcac97058d98e4788cd1c9082d5` | BSD-2-Clause |
| Backend build stage | `golang:1.27.5-trixie` | `sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c` | BSD-3-Clause |
| Backend runtime | `debian:trixie-20261123-slim`: provides the glibc, `libstdc++`, `libgcc_s` and `libtinfo` that wasi-sdk's clang and lld need (checked 2026-12-12; `distroless/cc-debian13` lacks `libtinfo`) | `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0` | Debian (DFSG) |
| Rust guest toolchain (2026-12-16) | `rust:1.100.1-slim-trixie`; only `rustc`, `rust-lld` and the `wasm32-wasip1` library are shipped, 473 MB | `sha256:391b75c3f92c9be38199a8c5b93a4e05394f1b33e288aac99f327706f918a578` | MIT / Apache-2.0 |
| Go guest toolchain (2026-12-16) | Built from the backend build stage image; `compile`, `link` and the patched standard library are shipped, 173 MB | as the backend build stage | BSD-3-Clause |
| AssemblyScript guest toolchain (2026-12-16) | Node.js 26.15.0 from the frontend build stage image, `assemblyscript` 0.28.21, `@assemblyscript/wasi-shim` 0.1.0; pinned by `backend/toolchains/assemblyscript/package-lock.json`, 249 MB. Node needs Debian's `libatomic1` in the runtime stage | as the frontend build stage | MIT; Apache-2.0 |
| Grafana | `grafana/grafana:13.4.0` | `sha256:0dcf4655bb133fe9f477dadc16c89b28d3da234b4598221ea693c391ac0d68b2` | AGPL-3.0 |
| Mimir | `grafana/mimir:3.2.7` | `sha256:f040b3af6573f8f84403888ff121b45f0d981369622a5f93740d157367346fa6` | AGPL-3.0 |
| Loki | `grafana/loki:3.7.11` | `sha256:4c86f2ad5003304c8da84d29da2279b04eb999d716f8089c88e4fa4a44b0781e` | AGPL-3.0 |
| Tempo | `grafana/tempo:3.1.2` | `sha256:9864b014568ad47fb5e8aab0a7b177c93fd4c0de73d80b2d7375a17cf0b0a731` | AGPL-3.0 |
| OpenTelemetry Collector | `otel/opentelemetry-collector-contrib:0.167.0`: the `otelcol-k8s` distribution has no Prometheus remote write exporter (§3, [observability.md §4](observability.md#4-collector-pipelines-and-transport)) | `sha256:f563e1c93442c64c14b6922c9ec92ef611b74af509987e17014e685d64f2b8d0` | Apache-2.0 |
| IPFS node, verification peer | `ipfs/kubo:v0.43.2` | `sha256:31b965f24ee47e3cb3832a5e3973f5102dd643932a9621a8c2fd7dbe5a0a799b` | MIT / Apache-2.0 |
| Backend and frontend images built on the VM (C, 2026-12-14) | Named `ft-lgtm.local/backend` and `ft-lgtm.local/frontend`, tagged with the first 12 hex digits of the Docker image ID, which is content-addressed and pins the image like a digest. `make deploy` builds them, moves them into k3s with `docker save` → `k3s ctr images import` and sets the tag through a temporary kustomize overlay (`images:`); pods use `imagePullPolicy: Never`. `k8s/` is rendered with `--load-restrictor LoadRestrictionsNone` because the dashboards ConfigMap reads `../dashboards/`. A fixed digest in Git cannot work: the backend image depends on its build date (targeted package upgrade above) | — | — |
| Image builder on the VM (`make install`): builds the backend and frontend images and runs the backend test stage ([`rules/testing.md`](../../rules/testing.md) §2) | Docker Engine 29.10.2 from Docker's apt repository (`docker-ce`, `docker-ce-cli`, `containerd.io` 2.4.3, `docker-buildx-plugin` 0.39.1), versions pinned and held; repository key checked by SHA-256. Used through `sudo` only: no user joins the `docker` group (2026-12-13). `make test-integration` and `make scan` remove the build cache and images when they finish, so every build starts cold (2026-12-14: a kept cache filled the 31 GB disk and triggered kubelet disk-pressure eviction). The removal covers every unused Docker image and the whole build cache on the host: the VM is dedicated to this project, and k3s keeps its images in containerd, which the removal does not touch (human decision 2026-12-14, after Codex review). The disk stays at 31 GB for the school computers, so space is saved instead (human decision 2026-12-16): after a successful rollout `make deploy` removes the application images of earlier deployments from k3s, so going back to an earlier revision needs a rebuild; `make scan` removes the Trivy databases; `make lint`, `make test` and `make scan` clear the Go build cache; `make install` clears the apt cache; and the backend image leaves out the wasi-sdk files of other targets than wasip1 and the Binaryen command-line tools | — | Apache-2.0 |
| Node Exporter (bonus, approved 2026-12-17) | `docker.io/prom/node-exporter:v1.13.1-distroless` (release 2026-11-19, Prometheus project) | `sha256:eff07245bb583af003f21fb238cea72480a0df30856f0d75337d8ca7ded1f9af` | Apache-2.0 |
| kube-state-metrics (bonus, approved 2026-12-17) | `registry.k8s.io/kube-state-metrics/kube-state-metrics:v2.21.0` (release 2026-12-09, built with client-go v0.37.4 for k3s v1.37). The official image is published on `registry.k8s.io` only | `sha256:f087de8d12aa88c73469aaec9e72371c299bab95ee662144ba7a31ce848b0b47` | Apache-2.0 |
| Probe pod, smoke query Job ([`rules/testing.md`](../../rules/testing.md) TS16, TS18) | `curlimages/curl:8.24.0` | `sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c` | curl |

Known-vulnerability lookup (Trivy 0.77.0, 2026-12-12, HIGH / CRITICAL with a fix available): Mimir, Loki, the
Collector and curl 0; Grafana 9 (Alpine packages, bundled Tempo data source plugin); Tempo 2 (collector modules); Kubo
51 (mostly the `gosu` entrypoint helper, built with Go 1.19); Debian slim 7 and nginx 33 (OS packages, fixed by the
next base image build); Node.js build stage 25 (not shipped). Gate handling: `rules/security.md` §7.
Re-check 2026-12-13 (backend and frontend images): `nginx:1.30.9-alpine` 3 (busybox); the other pins have no newer build
and the same counts. Both runtime images are built from this repository, so their findings fail `make scan`: the backend
runtime's 7 (glibc, OpenSSL, zstd) were reproduced by `make scan` on the built backend image (2026-12-13). Decided
2026-12-13: the backend runtime stage upgrades only the affected packages (`libc6`, `libc-bin`, `libssl3t64`,
`openssl-provider-legacy`, `libzstd1`) with `apt-get install --only-upgrade` until a base build includes the fixes;
the image contents then depend on the build date. Remove the upgrade when the base pin moves past it. 2026-12-17:
`login.defs` and `passwd` (CVE-2026-150246, HIGH, fixed in 1:4.17.5-0+deb13u1) were added to that list, since no base
build newer than `trixie-20261123` exists yet (human decision 2026-12-17). Frontend image (2026-12-14): the runtime's 3 (`busybox`, `busybox-binsh`, `ssl_client` 1.37.0-r31, fixed in r32) were
reproduced on the built image; `nginx:1.30.9-alpine` is still the newest stable build, so the runtime stage runs
`apk upgrade --no-cache` on those 3 packages only (human decision 2026-12-14). Remove it when the base pin moves past it.

### 3.2 Frontend packages

Approved 2026-12-14 (C). Exact versions in `frontend/package.json`, the lockfile committed and installed with `npm ci`
([`rules/security.md`](../../rules/security.md) SC1); an upgrade needs approval. Versions read from the npm registry on
2026-12-14.

| Use | Package | Version | License |
|---|---|---|---|
| Runtime | `react`, `react-dom` | 19.3.1 | MIT |
| Runtime: editor, individual CodeMirror modules instead of the `codemirror` meta package (`basicSetup` brings autocompletion, search and lint UI that are not needed) | `@codemirror/state`, `@codemirror/view`, `@codemirror/commands`, `@codemirror/language`, `@codemirror/lang-cpp` | 6.7.6, 6.44.3, 6.11.2, 6.13.1, 6.0.3 | MIT |
| Runtime: highlight tags for the token-based editor highlight style; already a dependency of `@codemirror/language` (approved 2026-12-14) | `@lezer/highlight` | 1.2.5 | MIT |
| Runtime: editor highlighting of the Polyglot languages, AssemblyScript through the TypeScript grammar (approved 2026-12-17 over `@codemirror/legacy-modes`, whose stream tokenizers tell fewer tokens apart). They bring `@codemirror/autocomplete` 6.20.4, `@codemirror/lint` 6.9.8 and `@lezer/rust`, `@lezer/go`, `@lezer/javascript`; the editor enables neither autocompletion nor linting | `@codemirror/lang-rust`, `@codemirror/lang-go`, `@codemirror/lang-javascript` | 6.0.2, 6.0.1, 6.2.5 | MIT |
| Build | `vite`, `@vitejs/plugin-react` (optional peer dependencies not installed) | 8.4.2, 6.3.1 | MIT |
| Build: TypeScript held at 6.0.3, not 7, because `typescript-eslint` 8.75.0 supports `typescript` `<6.1.0` only; move up when it supports 7 | `typescript` | 6.0.3 | Apache-2.0 |
| Build: types | `@types/react`, `@types/react-dom` | 19.3.3, 19.3.0 | MIT |
| Development tools ([`rules/clean-code.md`](../../rules/clean-code.md) §4, [`rules/testing.md`](../../rules/testing.md)) | `eslint`, `@eslint/js`, `typescript-eslint`, `eslint-plugin-react-hooks`, `prettier`, `eslint-config-prettier`, `stylelint`, `vitest` | 10.17.0, 10.0.1, 8.75.0, 7.1.1, 3.10.2, 10.2.0, 18.2.0, 5.1.2 | MIT |

Deferred: `stylelint-config-standard` and `stylelint-config-css-modules`; the token rules are configured directly.

### 3.3 Backend OpenTelemetry modules

Approved 2026-12-14 (C), the versions validated by the O4 PoC ([observability.md §6.1.1](observability.md#611-o4-poc-observations-2026-12-11));
pinned in `backend/go.mod` and `go.sum`. No `otelhttp`: the server span is created in `internal/httpapi`
([observability.md §3.1](observability.md#31-span-hierarchy)).

| Module | Version | License |
|---|---|---|
| `go.opentelemetry.io/otel`, `otel/sdk`, `otel/sdk/metric`, `otel/sdk/log` | v1.48.0 | Apache-2.0 |
| `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc`, `…/otlpmetric/otlpmetricgrpc` | v1.48.0 | Apache-2.0 |
| `go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc` | v0.24.0 | Apache-2.0 |
| `go.opentelemetry.io/contrib/bridges/otelslog` | v0.21.1 | Apache-2.0 |
| `golang.org/x/net` (indirect, through gRPC) | v0.64.0 | BSD-3-Clause |

`golang.org/x/net` was raised from v0.63.0 to fix GO-2026-7051 reported by govulncheck (approved 2026-12-14).

### 3.4 Short URL store

Approved 2026-12-16 (C); pinned in `backend/go.mod` and `go.sum`.

| Module | Version | License |
|---|---|---|
| `modernc.org/sqlite` (SQLite 3.54.1, pure Go) | v1.64.0 | BSD-3-Clause; SQLite is public domain |
| Linked with it: `modernc.org/libc`, `mathutil`, `memory`; `github.com/remyoudompheng/bigfft`; `github.com/dustin/go-humanize` | v1.80.1, v1.7.1, v1.12.1; 2023-01-29; v1.1.0 | BSD-3-Clause; BSD-3-Clause; MIT |

Chosen over `github.com/mattn/go-sqlite3` v1.14.55 (MIT): that driver needs cgo outside `internal/wasm`, and while the
database is locked it waits out its busy timeout instead of ending with the caller's context (252 ms against a 50 ms
deadline, measured 2026-12-16), which breaks the stage timeout. No known vulnerability for either (OSV, govulncheck, 2026-12-16).

## 4. Services, ports and routing

### 4.1 Ingress

| Host and path | Target service | Status |
|---|---|---|
| `lgtm.local /` | Frontend Service | C |
| `lgtm.local /api` | Backend Service | C |
| `lgtm.local /s/` (bonus) | Backend Service | C |
| `ipfs.lgtm.local` | IPFS Gateway Service | C |
| `grafana.lgtm.local` | Grafana Service | C |

Ingress controller: Traefik bundled with k3s (C, 2026-12-12; used by the IPFS and O4 PoCs). Its response timeout must
exceed the HTTP request timeout in [application.md §6.1](application.md#61-timeouts): 45 s (C, 2026-12-12). Applied as the
Traefik `ServersTransport` `app/backend` (`forwardingTimeouts.responseHeaderTimeout: 45s`,
`k8s/app/servers-transport.yaml`); the backend Service selects it with the annotation
`traefik.ingress.kubernetes.io/service.serverstransport: app-backend@kubernetescrd`. Checked 2026-12-14 with a delaying
server in a scratch namespace: 44 s → 200, 50 s → 504 after 45 s; without the transport, 50 s → 200.

### 4.2 Services

| Service | Port | Exposure | Consumers | Status |
|---|---|---|---|---|
| IPFS Gateway | 8080 | Via ingress only (`ipfs.lgtm.local`) | Browsers, short URL redirects | C |
| IPFS RPC | 5001 | ClusterIP only, never exposed | Backend | C |
| IPFS Swarm | 4001 | Reachable by the external IPFS peer network | External peers | C; `hostPort` 4001 TCP and UDP on the Kubo pod, no Service of type NodePort or LoadBalancer (2026-12-13, `rules/security.md` K6) |
| Verification peer RPC (Deep IPFS bonus) | 5001 | ClusterIP only | Backend availability verifier (with trace context) | C; 5001, Service `verification-peer-rpc` (human decision 2026-12-19, `docs/milestones.md` §5.4) |
| Pyroscope | — | ClusterIP only | Profile exporter, Grafana | **P**; port **D** |
| kube-state-metrics (bonus) | 8080 | Scrape target | Collector | C |
| Node Exporter (bonus) | 9100 | Scrape target | Collector | C |
| Kubelet / cAdvisor (bonus) | 10250 HTTPS | Scrape target (node agent) | Collector | C |
| Frontend, Backend | 8080 | Via ingress (§4.1) | Ingress | C; ClusterIP (2026-12-14) |
| Grafana | 3000 | Via ingress (§4.1) | Ingress, smoke Job | C; ClusterIP (2026-12-14) |
| Collector | 4317 (OTLP gRPC); 4319 and 4320 (OTLP gRPC, traces only, Deep IPFS bonus) | In-cluster, ClusterIP | Backend on 4317; IPFS node on 4319; verification peer on 4320 | C; port and Service type C (2026-12-14); 4319 and 4320 C (human decision 2026-12-19, `docs/milestones.md` §5.4) |
| Mimir | 8080 HTTP (remote write `/api/v1/push`, query `/prometheus`) | In-cluster, ClusterIP | Collector (write), Grafana (query) | C (2026-12-14) |
| Loki | 3100 HTTP (OTLP `/otlp`, query) | In-cluster, ClusterIP | Collector (write), Grafana (query) | C (2026-12-14) |
| Tempo | 3200 HTTP (query), 4317 OTLP gRPC (ingest) | In-cluster, ClusterIP | Grafana (3200), Collector (4317) | C (2026-12-14) |

## 5. Persistent storage

| Data | Volume | Backing | Status |
|---|---|---|---|
| IPFS repository | PVC → PV | VM local persistent storage | C |
| SQLite short URL mapping (bonus) | Short URL PVC `short-urls` → PV, mounted at `/data`; `LGTM_SHORT_URL_DATABASE` names the file | VM local persistent storage | C (2026-12-16) |
| Pyroscope profiles | Pyroscope PVC | VM local persistent storage | **P** |
| Verification peer repository (Deep IPFS bonus) | Ephemeral (not persisted) | — | C |
| Temporary compile workspace | emptyDir with `sizeLimit`, per-request directory ([`rules/security.md`](../../rules/security.md) K1) | — | C (2026-12-10); `sizeLimit` 512Mi, disk-backed (2026-12-14): above the 4-slot worst case, since exceeding it evicts the whole pod. `LGTM_WORKSPACE_ROOT` names a subdirectory of the mount, which the backend creates with mode `0700`; the mount point itself (`0777`) is refused (B3, 2026-12-13) |
| Mimir, Loki, Tempo data | PVC → PV, 4Gi requested each | VM local persistent storage | C (2026-12-14); retention 7 days (Mimir compactor, Loki compactor, Tempo `block_retention`) |
| Grafana data | emptyDir | — | C (2026-12-14); data sources and dashboards are provisioned, so only UI-made changes are lost on restart |

Replica constraint: a volume holding SQLite is mounted by the single backend replica only.
Storage class and access mode (C, 2026-12-14): the k3s default StorageClass `local-path`, `ReadWriteOnce`. `local-path`
does not enforce the requested size; disk use is bounded by retention. Requested sizes: IPFS 4Gi, Mimir, Loki, Tempo 4Gi each;
short URL mapping 256Mi (2026-12-16), not bounded by retention: mappings never expire.

## 6. IPFS network exposure and verification peer isolation

| Rule | Status |
|---|---|
| The IPFS node joins the public IPFS network through the swarm port so content is retrievable from public gateways by CID | C |
| If the VM is behind NAT without UPnP / IPv6, the limitation must be explained at evaluation (subject suggests a mobile network or remote server) | C (subject) |
| External check: open `<CID>` on a public gateway (`ipfs.orbitor.dev`, 2026-12-10; subject 1.2 suggests `inbrowser.link` and the public gateway checker list, which contains `ipfs.orbitor.dev`) from a different device or network; the in-cluster verification peer does not replace this check | C (subject) |
| The verification peer must not connect to the IPFS node; it discovers the IPFS node as a provider through the public network and retrieves no content | C (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |
| The verification peer uses an ephemeral repository | C |
| Verification peer RPC is reachable only from inside the cluster | C |
| How "no direct peering" is enforced: all three of a NetworkPolicy allowing egress only to DNS, the Collector and public addresses; `Swarm.AddrFilters` on every private range; mDNS off | C (human decision 2026-12-19, MS12 PoC `docs/poc/deep-ipfs.md`) |
| Whether two peers in the same VM / NAT observe public-network propagation | Resolved: they observe public provider discovery, not retrieval — [application.md A7](application.md#11-open-questions) |

## 7. Resource limits, security, RBAC and network policies

| Control | Applies to | Specification | Status |
|---|---|---|---|
| Resource requests and limits | Every workload | §7.1 | C (initial values 2026-12-14) |
| Health probes | Every workload | §7.1 | C (2026-12-14) |
| Security context | Frontend, backend, IPFS node, verification peer | Non-root, no privilege escalation, all capabilities dropped, `RuntimeDefault` seccomp, read-only root filesystem ([`rules/security.md`](../../rules/security.md) K1); Kubo compatibility C (2026-12-11) | C (2026-12-09) |
| Service account tokens | All workloads | Not mounted, except Collector and kube-state-metrics | C (2026-12-09) |
| Compiler limits | Isolated compiler process | CPU, memory, wall time, processes | See [application.md §4](application.md#4-compilation) |
| WASI limits | WASI sandbox | See [application.md §5](application.md#5-sandbox-restrictions-wasi-runtime) | — |
| Network policy | Application namespace; backend egress; observability backends | Default-deny ingress with explicit allows; backend egress only to IPFS RPC, verification peer RPC (Deep IPFS bonus), Collector, DNS; Mimir / Loki / Tempo ingress only from Collector and Grafana ([`rules/security.md`](../../rules/security.md) §5) | C (2026-12-09); enforcement by the k3s network policy controller C (human decision 2026-12-15, `make check` deny tests) |
| Grafana access | Grafana | Login required, anonymous access disabled, generated admin password | C (2026-12-09) |
| ServiceAccount + ClusterRole | Collector (infrastructure scraping, bonus) | `nodes/metrics` get; pods and nodes list and watch; no Secrets | C (2026-12-18) |
| ServiceAccount + ClusterRole | kube-state-metrics (bonus) | List and watch cluster objects | C |

### 7.1 Resource values and probes

Initial values (C, 2026-12-14), revisited from the MS7 measurement that also sets `RLIMIT_NPROC`. Every container has
CPU and memory limits. The backend memory limit covers the 4-slot worst case (4 × (1 GiB compiler + 256 MB Wasm
child), [application.md §6](application.md#6-concurrency-and-resource-lifecycle)), so the per-process limits fire
before the cgroup limit.

| Workload | CPU request / limit | Memory request / limit | Readiness | Liveness |
|---|---|---|---|---|
| Backend | 500m / 4 | 512Mi / 6Gi | `tcpSocket` 8080 | `tcpSocket` 8080 |
| Frontend | 50m / 200m | 32Mi / 64Mi | `httpGet /` 8080 | same |
| IPFS node | 200m / 1 | 256Mi / 1Gi | `httpGet /ipfs/bafkqaaa` 8080 (identity CID, no network) | `tcpSocket` 5001 |
| Verification peer (bonus, DEC-05 in `docs/milestones.md` §5.4) | 100m / 500m | 128Mi / 512Mi | `tcpSocket` 5001 | same |
| Collector | 100m / 500m | 128Mi / 512Mi | `health_check` extension, `httpGet /` 13133 | same |
| Mimir | 200m / 1 | 512Mi / 1Gi | `httpGet /ready` 8080 | `tcpSocket` 8080 |
| Loki | 100m / 500m | 256Mi / 512Mi | `httpGet /ready` 3100 | `tcpSocket` 3100 |
| Tempo | 100m / 500m | 256Mi / 1Gi | `httpGet /ready` 3200 | `tcpSocket` 3200 |
| Grafana | 100m / 500m | 128Mi / 512Mi | `httpGet /api/health` 3000 | same |
| Node Exporter (bonus; PoC values, DEC-06/07 in `docs/milestones.md` §5.3) | 20m / 200m | 32Mi / 64Mi | `httpGet /` 9100 | same |
| kube-state-metrics (bonus; PoC values) | 20m / 200m | 64Mi / 128Mi | `httpGet /readyz` 8081 | `httpGet /livez` 8080 |

The backend has no health endpoint; a `GET /healthz` is added only if a hang is observed.

Grafana admin password ([`rules/security.md`](../../rules/security.md) X3, X8; C, 2026-12-14): `make deploy` generates
it with `openssl rand` into the Secret `grafana-admin` only when the Secret does not exist; it is never written to Git
or logs. The README gives the `kubectl` command that reads it.

Third workloads keep upstream security defaults; deviations from K1 are listed in [`rules/security.md`](../../rules/security.md) §4.

## 8. Infrastructure metric sources (bonus)

| Source | Port | Provides | Status |
|---|---|---|---|
| Node Exporter (DaemonSet) | 9100 | Host CPU, memory, disk, network | C |
| kube-state-metrics | 8080 | Deployment replicas, pod phase and Ready, Deployment conditions, container restarts | C (2026-12-18) |
| Kubelet / cAdvisor | 10250 HTTPS, certificate verified with the cluster CA | Container CPU and memory | C (2026-12-18) |
| Metrics Server | — | Resource Metrics API only, if installed; **not** part of the monitoring pipeline | C |

PoC C1–C6 pass (human, 2026-12-18): versions, observations and the NetworkPolicy probe in
[`docs/poc/infra-observability.md`](../poc/infra-observability.md); summary in `docs/validation.md` §3.

All three sources are scraped by the collector's Prometheus receiver; pipeline and series policy:
[observability.md §4](observability.md#4-collector-pipelines-and-transport).

## 9. Deployment dependencies

| Component | Depends on |
|---|---|
| Backend | IPFS RPC Service, verification peer RPC Service (Deep IPFS bonus), Collector (OTLP); short URL PVC (bonus); Pyroscope if profiling is adopted |
| IPFS node | IPFS PVC; swarm reachability for public retrieval; Collector (traces) |
| Verification peer (Deep IPFS bonus) | External IPFS peer network; Collector (traces) |
| Collector | Mimir, Loki, Tempo; RBAC for scraping and metric sources (bonus) |
| kube-state-metrics (bonus) | Kubernetes API server, RBAC |
| Grafana | Mimir, Loki, Tempo data sources (Pyroscope if profiling is adopted) |
| Pyroscope | Pyroscope PVC (**P**) |
| Ingress | Frontend, Backend, IPFS Gateway, Grafana Services; local DNS / hosts entries |

Deployment order in the Makefile (C, 2026-12-12): packages → k3s → namespaces and network policies → Mimir, Loki,
Tempo → Collector → Grafana → kube-state-metrics and Node Exporter (bonus; their ClusterRoles and bindings are applied
before the namespace) → IPFS node → verification peer (bonus) → backend and frontend → ingress routes. The observability stack comes first
so the application records telemetry from its first start.

## 10. Delivery constraints (subject)

| Item | Specification |
|---|---|
| Makefile | Installs required packages and deploys the entire infrastructure on a newly created VM |
| Repository layout | `Makefile`, `README.md`, `backend/`, `frontend/`, `k8s/` (all manifests and configuration), `dashboards/` |
| README.md (subject ch. VI) | First line italicised: *This project has been created as part of the 42 curriculum by <login1>[, <login2>…].*; sections **Description**, **Instructions**, **Resources** (references and a description of how AI was used, for which tasks and parts) |

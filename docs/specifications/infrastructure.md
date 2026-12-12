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
| VM definition | `Vagrantfile` at the repository root (VirtualBox, `bento/ubuntu-24.04` pinned, 6 vCPU, 12 GB, NAT + host-only `192.168.56.10`); packages and deployment belong to `make`, except `make` itself (shell provisioner) | C (2026-12-10; provisioner 2026-12-12) |
| Cluster | Local Kubernetes cluster inside the VM; distribution k3s | C (2026-12-09) |
| Name resolution | Local DNS / hosts entries map the three hostnames to the ingress. `make` adds them to the VM's `/etc/hosts` (host-only address `192.168.56.10`); setting up the host machine is documented in the README | C; mechanism C (2026-12-12) |
| `make` on a fresh VM | The base box has no `make`; the `Vagrantfile` shell provisioner installs it on `vagrant up` | C (2026-12-12) |
| Cloud services | None | C |

## 3. Workloads

| Workload | Kind | Contents | Constraints | Status |
|---|---|---|---|---|
| Frontend | Deployment | Static web server | — | C |
| Backend | Deployment, **single replica** | API server with execution semaphore; temporary workspace; isolated compiler process; WASI runtime; SQLite short URL store (bonus); availability verifier (bounded background worker, Deep IPFS bonus) | Single replica. Dependents: SQLite file on one PVC; process-local execution semaphore | C |
| IPFS node | Kubo workload | IPFS repository on PVC; OTLP span export (**V**, [observability.md §3.3](observability.md#33-deep-ipfs-integration)) | — | C; workload kind **D** |
| Verification peer | Kubo workload | Independent Kubo peer, ephemeral repository; OTLP span export (**V**) | See §6. Exists only for the Deep IPFS bonus (2026-12-09) | C; workload kind **D** |
| OpenTelemetry Collector | Workload | OTLP receiver, Prometheus receiver | See [observability.md §4](observability.md#4-collector-pipelines-and-transport) | C; workload kind **D** |
| Mimir, Loki, Tempo | Workloads | Metrics, logs, traces backends | Storage **D** (§5) | C; workload kind **D** |
| Grafana | Workload | Dashboards and data sources | — | C; workload kind **D** |
| Pyroscope | Workload | Profile backend, PVC | Exists only for the profiling bonus | **P**; workload kind **D** |
| Node Exporter (bonus) | DaemonSet | Host metrics, read-only host mounts | — | C |
| kube-state-metrics (bonus) | Deployment | Object state metrics | List / watch via Kubernetes API server | C |

Upstream equivalents (Prometheus for Mimir, Jaeger for Tempo, Alloy for the collector) are allowed by the subject;
the architecture selects Mimir, Loki, Tempo and the OpenTelemetry Collector.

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
exceed the HTTP request timeout in [application.md §6.1](application.md#61-timeouts): 45 s (C, 2026-12-12).

### 4.2 Services

| Service | Port | Exposure | Consumers | Status |
|---|---|---|---|---|
| IPFS Gateway | 8080 | Via ingress only (`ipfs.lgtm.local`) | Browsers, short URL redirects | C |
| IPFS RPC | 5001 | ClusterIP only, never exposed | Backend | C |
| IPFS Swarm | 4001 | Reachable by the external IPFS peer network | External peers | C; Service type and host exposure **D** |
| Verification peer RPC (Deep IPFS bonus) | — | ClusterIP only | Backend availability verifier (with trace context) | C; port **D** |
| Pyroscope | — | ClusterIP only | Profile exporter, Grafana | **P**; port **D** |
| kube-state-metrics (bonus) | 8080 | Scrape target | Collector | C |
| Node Exporter (bonus) | 9100 | Scrape target | Collector | C |
| Kubelet / cAdvisor (bonus) | 10250 HTTPS | Scrape target (node agent) | Collector | C |
| Frontend, Backend, Grafana | — | Via ingress (§4.1) | Ingress | C; ports and Service type **D** |
| Collector | — | In-cluster | Backend (OTLP); Kubo peers (OTLP, **V**) | C; ports and Service type **D** |
| Mimir, Loki, Tempo | — | In-cluster | Collector (write), Grafana (query) | C; ports and Service type **D** |

## 5. Persistent storage

| Data | Volume | Backing | Status |
|---|---|---|---|
| IPFS repository | PVC → PV | VM local persistent storage | C |
| SQLite short URL mapping (bonus) | Short URL PVC → PV | VM local persistent storage | C |
| Pyroscope profiles | Pyroscope PVC | VM local persistent storage | **P** |
| Verification peer repository (Deep IPFS bonus) | Ephemeral (not persisted) | — | C |
| Temporary compile workspace | emptyDir with `sizeLimit`, per-request directory ([`rules/security.md`](../../rules/security.md) K1) | — | C (2026-12-10); `sizeLimit` value **D** |
| Mimir, Loki, Tempo data | Not specified | — | **D** |

Replica constraint: a volume holding SQLite is mounted by the single backend replica only.
Access modes and storage class are **D**.

## 6. IPFS network exposure and verification peer isolation

| Rule | Status |
|---|---|
| The IPFS node joins the public IPFS network through the swarm port so content is retrievable from public gateways by CID | C |
| If the VM is behind NAT without UPnP / IPv6, the limitation must be explained at evaluation (subject suggests a mobile network or remote server) | C (subject) |
| External check: open `<CID>` on a public gateway (`ipfs.orbitor.dev`, 2026-12-10; the subject suggests `ipfs.io`) from a different device or network; the in-cluster verification peer does not replace this check | C (subject) |
| The verification peer must not peer directly with the IPFS node; it discovers providers and retrieves content through the external peer network | C |
| The verification peer uses an ephemeral repository | C |
| Verification peer RPC is reachable only from inside the cluster | C |
| How "no direct peering" is enforced (peering config, network policy, or both) | **D** |
| Whether two peers in the same VM / NAT observe public-network propagation | **V** — [application.md A7](application.md#11-open-questions) |

## 7. Resource limits, security, RBAC and network policies

| Control | Applies to | Specification | Status |
|---|---|---|---|
| Resource requests and limits | Backend deployment | Defined | C; values **D** |
| Health probes | Backend deployment | Defined | C; probe types and endpoints **D** |
| Security context | Frontend, backend, IPFS node, verification peer | Non-root, no privilege escalation, all capabilities dropped, `RuntimeDefault` seccomp, read-only root filesystem ([`rules/security.md`](../../rules/security.md) K1); Kubo compatibility C (2026-12-11) | C (2026-12-09) |
| Service account tokens | All workloads | Not mounted, except Collector and kube-state-metrics | C (2026-12-09) |
| Compiler limits | Isolated compiler process | CPU, memory, wall time, processes | See [application.md §4](application.md#4-compilation) |
| WASI limits | WASI sandbox | See [application.md §5](application.md#5-sandbox-restrictions-wasi-runtime) | — |
| Network policy | Application namespace; backend egress; observability backends | Default-deny ingress with explicit allows; backend egress only to IPFS RPC, verification peer RPC (Deep IPFS bonus), Collector, DNS; Mimir / Loki / Tempo ingress only from Collector and Grafana ([`rules/security.md`](../../rules/security.md) §5) | C (2026-12-09); enforcement by the k3s network policy controller **V** |
| Grafana access | Grafana | Login required, anonymous access disabled, generated admin password | C (2026-12-09) |
| ServiceAccount + ClusterRole | Collector (infrastructure scraping, bonus) | Read nodes, pods, endpoints and kubelet metrics | C |
| ServiceAccount + ClusterRole | kube-state-metrics (bonus) | List and watch cluster objects | C |

Limits and probes for workloads other than the backend are **D**. Third-party workloads keep upstream security defaults; deviations from K1 are listed in [`rules/security.md`](../../rules/security.md) §4.

## 8. Infrastructure metric sources (bonus)

| Source | Port | Provides | Status |
|---|---|---|---|
| Node Exporter (DaemonSet) | 9100 | Host CPU, memory, disk, network | C |
| kube-state-metrics | 8080 | Deployment replicas, pod phase, object conditions | C |
| Kubelet / cAdvisor | 10250 HTTPS | Container CPU, memory, restarts | C |
| Metrics Server | — | Resource Metrics API only, if installed; **not** part of the monitoring pipeline | C |

All three sources are scraped by the collector's Prometheus receiver; pipeline and series policy:
[observability.md §4](observability.md#4-collector-pipelines-and-transport).

## 9. Deployment dependencies

| Component | Depends on |
|---|---|
| Backend | IPFS RPC Service, verification peer RPC Service (Deep IPFS bonus), Collector (OTLP); short URL PVC (bonus); Pyroscope if profiling is adopted |
| IPFS node | IPFS PVC; swarm reachability for public retrieval; Collector if span export is validated |
| Verification peer (Deep IPFS bonus) | External IPFS peer network; Collector if span export is validated |
| Collector | Mimir, Loki, Tempo; RBAC for scraping and metric sources (bonus) |
| kube-state-metrics (bonus) | Kubernetes API server, RBAC |
| Grafana | Mimir, Loki, Tempo data sources (Pyroscope if profiling is adopted) |
| Pyroscope | Pyroscope PVC (**P**) |
| Ingress | Frontend, Backend, IPFS Gateway, Grafana Services; local DNS / hosts entries |

Deployment order in the Makefile (C, 2026-12-12): packages → k3s → namespaces and network policies → Mimir, Loki,
Tempo → Collector → Grafana → IPFS node → backend and frontend → ingress routes. The observability stack comes first
so the application records telemetry from its first start.

## 10. Delivery constraints (subject)

| Item | Specification |
|---|---|
| Makefile | Installs required packages and deploys the entire infrastructure on a newly created VM |
| Repository layout | `Makefile`, `README.md`, `backend/`, `frontend/`, `k8s/` (all manifests and configuration), `dashboards/` |
| README.md (subject ch. VI) | First line italicised: *This project has been created as part of the 42 curriculum by <login1>[, <login2>…].*; sections **Description**, **Instructions**, **Resources** (references and a description of how AI was used, for which tasks and parts) |

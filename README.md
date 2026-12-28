*This project has been created as part of the 42 curriculum by donghank, pzinurov.*

# ft_lgtm

## Description

ft_lgtm ("Looks Good To Monitor") is a code execution playground with full observability. You write a program in
C, Rust, Go or AssemblyScript in the browser and press Run. The backend compiles it to WebAssembly and runs it in a WASI sandbox with time, memory and
output limits. It then publishes the source and output as an IPFS directory, which can be opened from `ipfs.lgtm.local`
or from a public gateway, and gives it a short URL such as `lgtm.local/s/0aB9zZ4xYk`.

Every request is instrumented with OpenTelemetry. The OpenTelemetry Collector sends the data to the LGTM stack:

- **Loki**: logs, correlated with traces through the trace ID
- **Grafana**: four provisioned dashboards. *Executions* shows successful, failed and total runs,
  the success rate, runs per minute, runs and duration by language, the distribution of durations, the backend logs, short URLs created and opened, and how long a new upload takes to become findable on
  the public IPFS network (below). *Traces* shows duration
  over time, the mean, the longest, the slowest, the failed and the latest runs, and its exemplars open the matching trace.
  *Infrastructure* shows node CPU and memory, container CPU and memory, Deployment replicas, pod and Deployment health,
  and container restarts. *Profiling* shows the CPU time, memory, allocations and hot functions of each run, with a link to
  its trace.
- **Tempo**: traces of every run (HTTP request, compile, execute, IPFS upload with the IPFS node's own spans inside it,
  short URL)
- **Mimir**: metrics, with exemplars

The Collector also scrapes the cluster every 15 s: Node Exporter (host), kube-state-metrics (Kubernetes objects) and
the Kubelet's cAdvisor endpoint (containers). Only an allow-list of 13 metrics with a few labels is stored, under
`source="infrastructure"`; application metrics carry `source="application"`.

**Deep IPFS integration.** The IPFS node (Kubo) exports its own spans, so the `ipfs.upload` span of a run contains
Kubo's add, pin and blockstore work. After each upload, a second Kubo node, the *verification peer*, looks for our node
as a provider of the new CID on the public IPFS network, in a trace of its own linked to the upload. The *Public
provider discovery latency* panel shows how long that takes; each point opens its trace. The verification peer has no
path to our node inside the cluster (network policy, address filters, no mDNS), so the time covers the announcement
travelling through public routing (the DHT and the delegated HTTP router). It measures when the content becomes
findable, not a download: a new CID exists only on our node, so downloading it would need a connection to our node,
which would measure the cluster network instead. The measurements behind this choice are in `docs/poc/deep-ipfs.md`.
Only Kubo spans under an application trace are kept (parent-based sampling); Kubo's own background traffic is not
recorded.

Known limit: discovery depends on the public IPFS network, so a check can time out (180 s). It is then counted as
`timeout` in *Availability verifications by result*; the run, its CID and its short URL are not affected. In an
overnight test, the first 4 of 48 checks timed out, all within about 30 minutes, after the system had run for over 9
hours without any upload; the other 44 succeeded. During the timeouts the lookups that completed found no provider
record for the new CIDs. The cause of those timeouts is not confirmed. A likely cause of two later failures: behind NAT
the IPFS node is reachable only through relay addresses, and while it has none, Kubo drops the announcement of a new CID
and does not retry before the next scheduled round (every 22 hours). Before a demonstration, check that this prints a
number above 0:

```sh
vagrant ssh -c 'id=$(sudo k3s kubectl -n app exec deploy/ipfs -- ipfs id) && grep -c p2p-circuit <<<"$id"'
```

The first check after a start also takes longer (about a minute in our tests).

Other known limits:

- Every successful run is pinned on the IPFS node and published for good. There is no unpinning and no rate limit, so
  many runs can fill its storage; the source (64 KiB) and output (10 kB) limits bound each upload.
- When an upload times out after Kubo has already pinned the directory, the pin stays although its CID is never shown.
- Profiling costs a little time and memory, so a program just below the 5 s or 10 MB limit can exceed it with profiling on.

Everything runs inside one VirtualBox VM on a k3s cluster. No cloud service is used; the only external connection is
the IPFS node and the verification peer joining the public IPFS network.

| Hostname | Serves |
|---|---|
| `lgtm.local` | Editor, execution API and short URLs |
| `grafana.lgtm.local` | Grafana |
| `ipfs.lgtm.local` | IPFS gateway |

A short URL redirects to the directory on `ipfs.lgtm.local`. It is kept in a SQLite file on a persistent volume, so it
survives a restart of the backend. It works wherever `lgtm.local` resolves to this VM; to share with anyone else, send
the public gateway link. If no short URL can be created, the run still succeeds and keeps its IPFS links.

The design is documented in `docs/architecture/` (diagrams) and `docs/specifications/` (behaviour and decisions).

### Architecture

```mermaid
flowchart LR
    B[Browser] -->|HTTP| FE[nginx: React editor]
    B -->|"POST /api/run, GET /s/:id"| API[Go backend]
    API --> CO[Compiler process]
    API --> SB[Wasmtime sandbox process]
    API --> DB[(SQLite: short URLs)]
    API -->|add and pin| IPFS[Kubo node]
    API -.->|find providers| PEER[Verification peer]
    API -->|OTLP| OC[OpenTelemetry Collector]
    IPFS -->|spans| OC
    OC --> LGTM[Loki, Tempo, Mimir] --> G[Grafana]
```

What happens when a user presses Run:

```mermaid
sequenceDiagram
    actor U as Browser
    participant B as Go backend
    participant S as Compiler and sandbox
    participant I as IPFS
    participant G as Grafana

    U->>B: source code
    B->>S: compile to WASM, then run (5 s, 10 MB)
    S-->>B: output
    B->>I: save code and output
    I-->>B: CID
    B-->>U: output, IPFS link, short URL
    B-)G: traces, metrics, logs (through the Collector)
```

Diagram sources for the application, infrastructure and observability flows are in `docs/architecture/*.mmd`.

### Team and contributions

Two-person team project. My responsibilities (donghank): overall system architecture, backend, frontend
application flow and UI modularization, observability integration and K3s deployment. Implementation was AI-assisted
under our direction, as described in [AI usage](#ai-usage).

## Instructions

Requirements on the host: VirtualBox and Vagrant. The VM uses 6 vCPUs, 8 GB of RAM and up to 31 GB of disk.

From the repository on the host (no root needed there):

```sh
make          # start the VM, then inside it: install packages, Docker Engine and k3s, add the hostnames to the VM's
              # /etc/hosts, build and deploy; then on the host: show the Grafana login and open http://lgtm.local in
              # Firefox. It returns when Firefox closes
make check    # smoke runs, telemetry and network policy checks against the cluster
make check-failures   # after make check: injects one infrastructure fault at a time, checks the behaviour and restores it
make clean    # remove build output, build caches and unused Docker images in the VM; the cluster, its data and the installed tools stay
make re       # make clean, then make: rebuild both images from scratch and deploy them
```

Run on the host, every target except `make browser` and `make password` starts the VM with `vagrant up` and runs inside it through
`vagrant ssh`; the `sudo` the scripts use is the VM's. Inside the VM (`vagrant ssh`, then `cd /vagrant`) the same
targets run directly.

To open the sites from the host machine, the three hostnames must resolve to `192.168.56.10`.

- **With root on the host:** add this line to its hosts file (`/etc/hosts`, or
  `C:\Windows\System32\drivers\etc\hosts`):

  ```
  192.168.56.10 lgtm.local grafana.lgtm.local ipfs.lgtm.local
  ```

- **Without root (e.g. 42 school computers):** start Chromium or Chrome with its own host mapping. A separate
  `--user-data-dir` makes the flag apply even when the browser is already open:

  ```sh
  chromium-browser --user-data-dir=/tmp/lgtm-browser \
    --host-resolver-rules="MAP lgtm.local 192.168.56.10, MAP *.lgtm.local 192.168.56.10" \
    http://lgtm.local
  ```

  For the Chrome flatpak, replace `chromium-browser` with `flatpak run com.google.Chrome`.

- **Without root, with Firefox:** send Firefox through an SSH SOCKS proxy into the VM, whose `/etc/hosts` already
  holds the three hostnames (`make` adds them). Run on the host, from the repository, once `make` has deployed:

  ```sh
  make browser                                      # what make does at the end: opens http://lgtm.local
  make browser URL=http://grafana.lgtm.local        # or any other URL (same as scripts/browser.sh <url>)
  ```

  It starts the proxy (`vagrant ssh -- -N -D 127.0.0.1:1080`), writes a separate Firefox profile so your usual
  browsing stays direct, and stops the proxy when Firefox closes. The profile is under `/tmp`, or under
  `~/snap/firefox/common` for the Firefox snap, which cannot see the host's `/tmp`. `LGTM_PROXY_PORT` and
  `LGTM_FIREFOX_PROFILE` change the port and the profile directory.

Then open `http://lgtm.local`, run the example program, and follow the IPFS link in the result.
Grafana is at `http://grafana.lgtm.local`, user `admin`. `make` generates the password and shows it at the end;
`make password` on the host shows it again. Both show it on a terminal only, never in redirected output.

Development gates (from the host or inside the VM): `make tools` once (Go, Node.js and the gate tools, checksum-verified), then
`make lint`, `make test`, `make test-integration` and `make scan`.

## Resources

- OpenTelemetry: [documentation](https://opentelemetry.io/docs/), [Go SDK](https://opentelemetry.io/docs/languages/go/),
  [Collector](https://opentelemetry.io/docs/collector/)
- Grafana: [Grafana](https://grafana.com/docs/grafana/latest/), [Loki](https://grafana.com/docs/loki/latest/),
  [Tempo](https://grafana.com/docs/tempo/latest/), [Mimir](https://grafana.com/docs/mimir/latest/),
  [exemplars](https://grafana.com/docs/grafana/latest/fundamentals/exemplars/)
- WebAssembly: [WASI](https://wasi.dev/), [wasi-sdk](https://github.com/WebAssembly/wasi-sdk),
  [Wasmtime](https://docs.wasmtime.dev/)
- IPFS: [IPFS docs](https://docs.ipfs.tech/), [Kubo RPC API](https://docs.ipfs.tech/reference/kubo/rpc/),
  [Kubo tracing](https://github.com/ipfs/boxo/blob/main/docs/tracing.md),
  [content routing](https://docs.ipfs.tech/concepts/how-ipfs-works/#how-content-routing-works-in-ipfs)
- Kubernetes: [k3s](https://docs.k3s.io/), [Kubernetes documentation](https://kubernetes.io/docs/home/),
  [Network Policies](https://kubernetes.io/docs/concepts/services-networking/network-policies/),
  [Node Exporter](https://github.com/prometheus/node_exporter),
  [kube-state-metrics](https://github.com/kubernetes/kube-state-metrics),
  [Prometheus receiver](https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/main/receiver/prometheusreceiver)
- Google SRE book, [Monitoring Distributed Systems](https://sre.google/sre-book/monitoring-distributed-systems/)

### AI usage

AI was used as a coding partner under human direction. The humans made every design decision: architecture,
specifications, versions, security posture and the values of every open question. Those decisions are recorded with
dates in `docs/specifications/`.

- **Claude (Claude Code)**: drafted specifications and rules from our decisions, ran isolated proofs of concept
  (`poc/`), and implemented the backend, frontend, manifests, dashboards and scripts. It also ran lint, tests and
  scans.
- **Codex and Gemini**: read-only reviewers. Codex reviewed diffs, and Gemini checked consistency across the
  repository (`agent-workflow.md`). Claude applied or rejected each finding with a recorded reason.
- **Codex**: also wrote the plans of the milestones from MS8 on, which the humans approved before work started.
- **Humans**: approved each runtime dependency and every commit, and performed and recorded the manual validation
  (`docs/validation.md`).

The rules that govern the agents are in `AGENTS.md`, `agent-workflow.md` and `rules/`.

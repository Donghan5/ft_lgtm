*This project has been created as part of the 42 curriculum by donghank, pzinurov.*

# ft_lgtm

## Description

ft_lgtm ("Looks Good To Monitor") is a code execution playground with full observability. You write a C program in
the browser and press Run. The backend compiles it to WebAssembly and runs it in a WASI sandbox with time, memory and
output limits. It then publishes the source and output as an IPFS directory, which can be opened from `ipfs.lgtm.local`
or from a public gateway.

Every request is instrumented with OpenTelemetry. The OpenTelemetry Collector sends the data to the LGTM stack:

- **Loki**: logs, correlated with traces through the trace ID
- **Grafana**: two provisioned dashboards. *Executions* shows successful, failed and total runs. *Traces* shows duration
  over time, the mean, the longest and the slowest runs, and its exemplars open the matching trace.
- **Tempo**: traces of every run (HTTP request, compile, execute, IPFS upload)
- **Mimir**: metrics, with exemplars

Everything runs inside one VirtualBox VM on a k3s cluster. No cloud service is used; the only external connection is
the IPFS node joining the public swarm.

| Hostname | Serves |
|---|---|
| `lgtm.local` | Editor and execution API |
| `grafana.lgtm.local` | Grafana |
| `ipfs.lgtm.local` | IPFS gateway |

The design is documented in `docs/architecture/` (diagrams) and `docs/specifications/` (behaviour and decisions).

## Instructions

Requirements on the host: VirtualBox and Vagrant. The VM uses 6 vCPUs, 8 GB of RAM and up to 31 GB of disk.

Run everything inside the VM:

```sh
vagrant up
vagrant ssh
cd /vagrant
make          # install packages, Docker Engine and k3s, add the hostnames to the VM's /etc/hosts, build and deploy
make check    # smoke runs, telemetry and network policy checks against the cluster
```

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
  holds the three hostnames (`make` adds them). Run from the repository on the host; a separate profile keeps your
  usual browsing direct:

  ```sh
  vagrant ssh -- -N -D 127.0.0.1:1080 &
  mkdir -p /tmp/lgtm-firefox
  cat > /tmp/lgtm-firefox/user.js <<'EOF'
  user_pref("network.proxy.type", 1);
  user_pref("network.proxy.socks", "127.0.0.1");
  user_pref("network.proxy.socks_port", 1080);
  user_pref("network.proxy.socks_version", 5);
  user_pref("network.proxy.socks_remote_dns", true);
  EOF
  firefox --no-remote --profile /tmp/lgtm-firefox http://lgtm.local
  ```

  Stop the proxy with `kill %1` (or close its terminal) when you are done.

Then open `http://lgtm.local`, run the example program, and follow the IPFS link in the result.
Grafana is at `http://grafana.lgtm.local`, user `admin`. `make` generates the password; read it inside the VM with:

```sh
sudo k3s kubectl -n observability get secret grafana-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

Development gates (inside the VM): `make tools` once (Go, Node.js and the gate tools, checksum-verified), then
`make lint`, `make test`, `make test-integration` and `make scan`.

## Resources

- OpenTelemetry: [documentation](https://opentelemetry.io/docs/), [Go SDK](https://opentelemetry.io/docs/languages/go/),
  [Collector](https://opentelemetry.io/docs/collector/)
- Grafana: [Grafana](https://grafana.com/docs/grafana/latest/), [Loki](https://grafana.com/docs/loki/latest/),
  [Tempo](https://grafana.com/docs/tempo/latest/), [Mimir](https://grafana.com/docs/mimir/latest/),
  [exemplars](https://grafana.com/docs/grafana/latest/fundamentals/exemplars/)
- WebAssembly: [WASI](https://wasi.dev/), [wasi-sdk](https://github.com/WebAssembly/wasi-sdk),
  [Wasmtime](https://docs.wasmtime.dev/)
- IPFS: [IPFS docs](https://docs.ipfs.tech/), [Kubo RPC API](https://docs.ipfs.tech/reference/kubo/rpc/)
- Kubernetes: [k3s](https://docs.k3s.io/), [Kubernetes documentation](https://kubernetes.io/docs/home/),
  [Network Policies](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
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
- **Humans**: approved each runtime dependency and every commit, and performed and recorded the manual validation
  (`docs/validation.md`).

The rules that govern the agents are in `AGENTS.md`, `agent-workflow.md` and `rules/`.

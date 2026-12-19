# MS11 PoC results (2026-12-17, agent run)

Plan: `docs/milestones.md` §5.3 (DEC-09). Development VM, k3s v1.37.3+k3s1, single node `ft-lgtm`, namespace
`poc-infra` with default-deny ingress. Raw query output was kept out of Git. The PoC code (`poc/infra-observability/`)
was removed after the implementation (TS22); its Collector configuration lives on in
`k8s/observability/config/collector.yaml`, its exporter manifests in `k8s/observability/`, and its NetworkPolicy probe in
`make check`.

Versions: Node Exporter v1.13.1 (distroless), kube-state-metrics v2.21.0, Collector contrib 0.167.0 (Prometheus
receiver, Kubernetes service discovery), Mimir 3.2.7, all pinned by digest as in `infrastructure.md` §3.1. Scrape
interval 15 s, 180 s of collection per run.

## Observations

| Item | Observation |
|---|---|
| C1 Node Exporter | `up` = 1 with host PID and read-only `/proc` and `/sys` mounts only, no host network, UID 65534, read-only root. Node memory usage 0.28 of the VM's 7.9 GB and node CPU from `mode="idle"` are host values, not the container's (its limit is 64 Mi) |
| C2 kube-state-metrics | `up` = 1 with list/watch on pods, nodes, deployments and daemonsets only. Replicas, phase, Ready and restart series of every namespace are present. `--resources` must be one quoted argument: a YAML flow list splits it at the commas |
| C3 Kubelet / cAdvisor | `up` = 1 over HTTPS on 10250 with the ServiceAccount token and the cluster CA (`ca.crt`): the Kubelet serving certificate verifies, no `insecure_skip_verify`. `get` on `nodes/metrics` is enough |
| C4 Prometheus receiver | Pod and node discovery, `metric_relabel_configs` keep and `labelkeep` work in 0.167.0. Three labels outside the relabel rules still reach Mimir and need the Collector to remove them: `otel_scope_name` and `otel_scope_version` (cleared by a `transform` processor on the scope), `instance` (removed with `service.instance.id` by a `resource` processor), and the `target_info` series (`target_info.enabled: false` on the remote write exporter) |
| C5 Mimir series | Raw: 5,859 series, 454 metric names, 120 label names (cAdvisor 3,596, kube-state-metrics 1,202, Node Exporter 1,061). With the candidate allow-list: 369 series, labels exactly `source`, `namespace`, `pod`, `container`, `node`, `deployment`, `cpu`, `mode`, `phase`, `condition`, plus `job` (below). Freshness 1-5 s per source |
| C5 collisions | Two series groups collide once their extra labels are dropped. cAdvisor's pod-level series (`container=""` and the pause container `POD`) collide with the container series: the receiver rejected 150 points of `container_cpu_usage_seconds_total` in one run ("inconsistent timestamps"). Dropping those series first removes every rejection. `kube_deployment_status_condition` has one series per `status` (true, false, unknown); without `status` they collapse into one with an arbitrary value. Keeping only `status="true"` leaves 30 series, all 1 |
| C5 panel queries | All five panels return data: node CPU and memory usage per node; CPU cores and working set per container (18 containers); restarts per container (e.g. `kubo` 1); desired minus available replicas per Deployment (all 0); pod count by phase (Running 17, Succeeded 3) |
| C6 cost | Filtered, 15 s: Collector 2m CPU and 58 Mi, Mimir 3m and 43 Mi, Node Exporter 9 Mi, kube-state-metrics 13 Mi. Raw: Collector 104 Mi, Mimir 96 Mi |
| C6 interval (2026-12-18) | Both runs back to back on another host's development VM, filtered, 180 s each, one `kubectl top` sample each, so the CPU figures are noisy. 15 s: Collector 11m CPU and 74 Mi, Mimir 11m and 42 Mi, 360 series. 30 s: Collector 6m and 59 Mi, Mimir 8m and 49 Mi, 372 series (one more Pending pod, not the interval). Node Exporter 8-9 Mi and kube-state-metrics 12 Mi in both. At 30 s every panel query still returns data and the Collector logged no error, but a `rate(...[1m])` window then holds two samples, and the freshness of `up` reached 26 s: the panel windows and the freshness limit of the check would need to grow with the interval |
| Re-run (2026-12-18) | After `filter/scrape` was added, both intervals ran again, 180 s each. Stored metric names equal the 13 of the allow-list (0 extra, 0 missing); 12 label names: `__name__`, `condition`, `container`, `cpu`, `deployment`, `job`, `mode`, `namespace`, `node`, `phase`, `pod`, `source`. `up` = 1 for all three jobs. 15 s: 348 series, oldest sample 15.5 s; panel query rows (node CPU, node memory, container CPU, container memory, restarts, replicas, phase) 1, 1, 18, 18, 21, 15, 5. 30 s: 357 series, oldest sample 24.5 s; rows 1, 1, **8**, 18, 22, 15, 5, so `rate(...[1m])` loses containers at 30 s |
| Re-run cost | `kubectl top`, one sample. 15 s: Collector 9m and 58 Mi, Mimir 11m and 48 Mi, Node Exporter 1m and 9 Mi, kube-state-metrics 1m and 12 Mi. 30 s: 9m and 56 Mi, 10m and 36 Mi, 1m and 8 Mi, 1m and 13 Mi |
| Re-run Collector log | Whole log captured per run: 18 lines, no error; two warnings, both deprecations (the `prometheusremotewrite` alias and the batch processor) |
| Access (`kubectl auth can-i`, all namespaces) | `collector`: get and list secrets no, get configmaps no, create pods no; get `nodes/metrics` yes, list pods yes. `kube-state-metrics`: everything no except list pods |
| NetworkPolicy probe | Not established. A new pod labelled `app=collector` (control) and one labelled `app=query` both got `curl` exit 7 (failed to connect) from both exporters for 60 s, at 15 s and at 30 s. A failing control proves nothing about the deny |
| NetworkPolicy diagnosis | Same moment, same targets. From an ephemeral container in the running Collector pod (`kubectl debug --profile=restricted`): Node Exporter 9100 http 200, kube-state-metrics 8080 http 200, Mimir 8080 http 200. From a new pod labelled `app=collector`: no answer in 60 s from either exporter (exit 7). Policy `exporters` admits `app=collector` on 9100 and 8080; the k3s journal holds no netpol line. Root cause unknown. Difference from the passing `make check` probes in namespace `app`: those start with `sleep`, wait for Ready, then `kubectl exec` curl; the PoC probe runs curl as its main command from container start |
| NetworkPolicy root cause (2026-12-18) | A probe bug, not the policy. `probe-pod.yaml` holds `probe-LABEL` and `app: LABEL` on one line and `probe.sh` replaced only the first with `sed s/LABEL/…/` (no `g`), so every probe pod carried the label `app=LABEL` and was admitted nowhere. Seen in `iptables-save`: the probe's chain applied only `default-deny-ingress`, and `kubectl get pod --show-labels` showed `app=LABEL` |
| NetworkPolicy re-run (2026-12-18) | `g` added; probe run the `make check` way (`sleep`, Ready, then `kubectl exec curl`), every target tried every 2 s for 30 s, control first. `app=collector`: Node Exporter 9100, kube-state-metrics 8080 and Mimir 8080 exit 0 on every attempt. `app=query`: both exporters exit 7 on every attempt, Mimir 8080 exit 0 on every attempt (so the probe pod itself has a working network). Same with the bug present: every target exit 7 for both labels, including the Mimir target the policy admits |
| Cleanup | `cleanup.sh` removed the namespace, both ClusterRoles and both bindings; nothing named `poc-infra` is left |

## Open for the human

- Decided 2026-12-18 (human): `job` is allowed, only true Deployment conditions are stored, and the interval is 15 s
  (`docs/milestones.md` §5.3 DEC-02, DEC-08).
- NetworkPolicy evidence (C1–C3 ingress limit): re-run done 2026-12-18 after the probe bug was fixed (Observations).
  The deny test with its control also goes into `make check` in step H (human decision 2026-12-18).
- The PoC Collector ClusterRole also grants `get` on pods and nodes; the approved product value (DEC-06/07) is list and
  watch only, so the product RBAC drops `get`.
- `kube_pod_status_phase` keeps one series per pod and phase (110 for 22 pods); a pod name changes with each replacement.

## Verdicts

Recorded by the human (`rules/testing.md` TS2, TS23). C1–C6 approved by the human after reviewing the observations above;
recorded by the agent on the human's explicit delegation (2026-12-18).

| Item | Verdict | Date |
|---|---|---|
| C1 | pass | 2026-12-18 |
| C2 | pass | 2026-12-18 |
| C3 | pass | 2026-12-18 |
| C4 | pass | 2026-12-18 |
| C5 | pass | 2026-12-18 |
| C6 | pass | 2026-12-18 |

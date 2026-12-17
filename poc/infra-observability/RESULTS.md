# MS11 PoC results (2026-12-17, agent run)

Plan: `docs/milestones.md` §5.3 (DEC-09). Development VM, k3s v1.37.3+k3s1, single node `ft-lgtm`, namespace
`poc-infra` with default-deny ingress. Raw query output stays in `results/` (not committed).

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
| C6 cost | Filtered, 15 s: Collector 2m CPU and 58 Mi, Mimir 3m and 43 Mi, Node Exporter 9 Mi, kube-state-metrics 13 Mi. Raw: Collector 104 Mi, Mimir 96 Mi. A 30 s interval was not measured |
| Cleanup | `cleanup.sh` removed the namespace, both ClusterRoles and both bindings; nothing named `poc-infra` is left |

## Open for the human

- `job` is not in the approved infrastructure label set (`observability.md` §2.3) but is the only label that tells the
  three `up` series apart, which the freshness check needs. Options: allow `job` (three fixed values), or drop it and
  check freshness per metric name instead.
- `status` is dropped, so only true Deployment conditions are stored; the alternative is to allow `status` for
  `kube_deployment_status_condition`.
- `kube_pod_status_phase` keeps one series per pod and phase (110 for 22 pods); a pod name changes with each replacement.

## Verdicts

Recorded by the human (`rules/testing.md` TS2, TS23).

| Item | Verdict | Date |
|---|---|---|
| C1 | | |
| C2 | | |
| C3 | | |
| C4 | | |
| C5 | | |
| C6 | | |

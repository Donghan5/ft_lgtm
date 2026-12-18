#!/bin/bash
# Prints the PoC Collector ConfigMap. Phase raw stores every scraped series; phase filtered applies the candidate
# allow-list (docs/milestones.md §5.3 DEC-02) and the label policy of observability.md §2.3 before storage.
set -euo pipefail
phase=$1
interval=${2:-15s}
readonly SERIES='up|node_cpu_seconds_total|node_memory_MemTotal_bytes|node_memory_MemAvailable_bytes|container_cpu_usage_seconds_total|container_memory_working_set_bytes|container_start_time_seconds|kube_pod_container_status_restarts_total|kube_pod_status_phase|kube_pod_status_ready|kube_deployment_spec_replicas|kube_deployment_status_replicas_available|kube_deployment_status_condition'
readonly LABELS='__name__|namespace|pod|container|node|deployment|cpu|mode|phase|condition'

# Pod-level cAdvisor series (container "" or the pause container "POD") collide with the container series once id,
# name and image are dropped, so they go first. A Deployment condition keeps only its status="true" series, whose value
# then says whether the condition holds; the false and unknown series would collide with it without the status label.
filter() {
  [[ $phase == filtered ]] || return 0
  cat <<YAML
          metric_relabel_configs:
            - {source_labels: [__name__, container], regex: 'container_.*;(POD)?', action: drop}
            - {source_labels: [__name__, status], regex: 'kube_deployment_status_condition;(false|unknown)', action: drop}
            - {source_labels: [__name__], regex: '$SERIES', action: keep}
            - {regex: '$LABELS', action: labelkeep}
YAML
}

cat <<YAML
apiVersion: v1
kind: ConfigMap
metadata: {name: collector, namespace: poc-infra}
data:
  collector.yaml: |
    receivers:
      prometheus:
        config:
          global: {scrape_interval: $interval}
          scrape_configs:
            - job_name: node-exporter
              kubernetes_sd_configs: [{role: pod, namespaces: {names: [poc-infra]}}]
              relabel_configs:
                - {source_labels: [__meta_kubernetes_pod_label_app], regex: node-exporter, action: keep}
                - {source_labels: [__meta_kubernetes_pod_node_name], target_label: node}
$(filter | sed 's/^/    /')
            - job_name: kube-state-metrics
              kubernetes_sd_configs: [{role: pod, namespaces: {names: [poc-infra]}}]
              relabel_configs:
                - {source_labels: [__meta_kubernetes_pod_label_app], regex: kube-state-metrics, action: keep}
                - {source_labels: [__meta_kubernetes_pod_container_port_number], regex: '8080', action: keep}
$(filter | sed 's/^/    /')
            - job_name: kubelet-cadvisor
              scheme: https
              metrics_path: /metrics/cadvisor
              kubernetes_sd_configs: [{role: node}]
              authorization: {credentials_file: /var/run/secrets/kubernetes.io/serviceaccount/token}
              tls_config: {ca_file: /var/run/secrets/kubernetes.io/serviceaccount/ca.crt}
              relabel_configs:
                - {source_labels: [__meta_kubernetes_node_name], target_label: node}
$(filter | sed 's/^/    /')
    processors:
      # The scrape_* series of each target are added after metric_relabel_configs, so the allow-list does not reach them.
      filter/scrape:
        error_mode: propagate
        metrics:
          metric:
            - 'IsMatch(name, "^scrape_")'
      transform/scope:
        metric_statements:
          - context: scope
            statements: ['set(name, "")', 'set(version, "")']
      resource/identity:
        attributes:
          - {key: service.instance.id, action: delete}
          - {key: server.address, action: delete}
          - {key: server.port, action: delete}
          - {key: url.scheme, action: delete}
      memory_limiter: {check_interval: 1s, limit_percentage: 80, spike_limit_percentage: 20}
      batch: {timeout: 1s}
      attributes/source:
        actions:
          - {key: source, value: infrastructure, action: upsert}
    exporters:
      prometheusremotewrite:
        endpoint: http://mimir:8080/api/v1/push
        resource_to_telemetry_conversion: {enabled: false}
        target_info: {enabled: $( [[ $phase == filtered ]] && echo false || echo true )}
    service:
      telemetry:
        logs: {level: info}
        metrics:
          readers:
            - pull: {exporter: {prometheus: {host: 0.0.0.0, port: 8888}}}
      pipelines:
        metrics:
          receivers: [prometheus]
          processors: [memory_limiter, $( [[ $phase == filtered ]] && echo 'filter/scrape, transform/scope, resource/identity, ' )attributes/source, batch]
          exporters: [prometheusremotewrite]
YAML

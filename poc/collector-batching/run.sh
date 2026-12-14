#!/bin/bash
# observability.md §4 (V): does exporter-side batching replace the deprecated batch processor in Collector 0.167.0?
# Runs inside the VM: validates both configurations and starts each for 8 s, keeping the Collector's own log.
set -uo pipefail
cd "$(dirname "$0")" || exit 1
readonly IMAGE=docker.io/otel/opentelemetry-collector-contrib:0.167.0@sha256:f563e1c93442c64c14b6922c9ec92ef611b74af509987e17014e685d64f2b8d0
mkdir -p logs
for config in processor exporter; do
  {
    echo "== $config: validate"
    sudo docker run --rm -v "$PWD:/conf:ro" "$IMAGE" validate --config="/conf/$config.yaml" 2>&1
    echo "exit $?"
    echo "== $config: start for 8 s"
    sudo timeout --signal=INT 8 docker run --rm -v "$PWD:/conf:ro" "$IMAGE" --config="/conf/$config.yaml" 2>&1
  } >"logs/$config.log"
done
grep -iH "deprecat\|error" logs/*.log

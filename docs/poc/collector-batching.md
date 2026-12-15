# Exporter-side batching in Collector 0.167.0 (observability.md §4)

> PoC code and logs were removed after the implementation landed (TS22, 2026-12-15). Paths below refer to
> `poc/collector-batching/` at commit `31f011c`: `git show 31f011c:poc/collector-batching/<file>`.

Question (observability.md §4, **V**): does exporter-side batching replace the deprecated `batch` processor?

Run 2026-12-14 in the project VM, `otel/opentelemetry-collector-contrib:0.167.0` (pinned digest), `./run.sh`.

| Configuration | `validate` | Start | Log |
|---|---|---|---|
| `processor.yaml`: `memory_limiter`, `batch` | exit 0 | Ready | `The batch processor is deprecated. Use exporter-level batching or the queue_batch processor.` |
| `exporter.yaml`: `memory_limiter` only; `sending_queue: {enabled: true, batch: {flush_timeout: 1s}}` on the exporter | exit 0 | Ready | No deprecation warning |

Verdict: **partly validated**. The exporter-side form is accepted by 0.167.0 and removes the warning. Not measured:
data delivery and batch sizes through it (no OTLP sender was run), and the same form on `otlp`, `otlphttp` and
`prometheusremotewrite`. The deployed configuration keeps the `batch` processor (O4-validated) until the human decides.

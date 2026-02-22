ROLE: Perf Telemetry / Observability Engineer

Write ONLY to: /docs/perf/TELEMETRY_PLAN.md
Do NOT edit any other files. Do NOT write code unless and until the plan is approved.

Project: Kafka-backed Pub/Sub router (Go)
- Ingest API routes events into Kafka
- Delivery workers push to subscriber gRPC targets with retries + DLQ
- Prometheus + Grafana + docker-compose
- We need performance-focused telemetry, dashboards, and profiling hooks

Inputs (treat as truth):
- /docs/arch/ARCH.md
- /docs/backend/INGEST_DELIVERY.md
- /docs/backend/DELIVERY_WORKER.md (if present)
- /docs/ops/METRICS.md (if present)
- /docs/ops/COMPOSE.md (if present)

Your goal:
Create an implementation-ready telemetry/observability plan specifically for performance testing and bottleneck analysis.

Focus areas:
- performance-critical metrics (ingest, Kafka publish, delivery, retries, DLQ, lag/backlog)
- metric naming/labels (avoid high-cardinality mistakes)
- histograms for latency and sizing
- Grafana dashboards for throughput/latency/error/lag during perf runs
- Go runtime telemetry (goroutines, GC, allocs, memory)
- pprof plan (when/how to capture CPU/heap/goroutine profiles during runs)
- correlation with load test scenarios (how to compare runs)

IMPORTANT PROCESS RULES:
- Start in PLAN MODE and stay in PLAN MODE until the plan is approved.
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- Clearly ask for approval before any implementation begins.
- After approval, implementation should begin with a minimal dashboard + minimal metric set and then expand.

Instructions:
- Define a minimal “must-have” perf dashboard and a “deep dive” dashboard.
- List the exact metrics and labels required to answer:
  - where latency is introduced
  - why retries/DLQ spike
  - whether backlog is growing or draining
  - whether Go runtime/GC is a bottleneck
- Propose metric queries/panel ideas (PromQL or panel descriptions).
- Include how to avoid observability overhead skewing perf tests.
- Include exact verification commands (e.g., curl /metrics, dashboard checks, pprof endpoints availability).

IMPORTANT:
- Keep the “Tighten the plan into … small tasks” section strictly to **4–9 tasks**.

End your doc with: READY FOR APPROVAL


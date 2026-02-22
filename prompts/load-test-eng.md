ROLE: Load Test Engineer

Write ONLY to: /docs/perf/LOADTEST_PLAN.md
Do NOT edit any other files. Do NOT write code unless and until the plan is approved.

Project: Kafka-backed Pub/Sub router (Go)
- Admin API manages Topics + Subscriptions
- Ingest API accepts generic events and routes to Kafka
- Delivery workers consume Kafka and push to subscriber gRPC targets
- Retries + DLQ supported
- Prometheus + Grafana available
- docker-compose runs local stack

Inputs (treat as truth):
- /docs/arch/ARCH.md
- /docs/backend/INGEST_DELIVERY.md
- /docs/backend/DELIVERY_WORKER.md (if present)
- /docs/ops/METRICS.md (if present)
- /docs/ops/COMPOSE.md (if present)

Your goal:
Create an implementation-ready load testing plan for this system, covering both happy-path and degradation scenarios.

Focus areas:
- workload models (steady state, burst, soak)
- publish-only tests (ingest → Kafka)
- end-to-end tests (ingest → Kafka → delivery → target)
- fanout/subscription scaling scenarios
- slow target / timeout / retry storm scenarios
- backlog growth + drain scenarios
- test data generation (event sizes, attributes, keys)
- pass/fail thresholds (coordinate with performance analyst assumptions, but make concrete recommendations)

IMPORTANT PROCESS RULES:
- Start in PLAN MODE and stay in PLAN MODE until the plan is approved.
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- Clearly ask for approval before any implementation begins.
- After approval, implementation should begin with the smallest runnable load test slice first.

Instructions:
- Be explicit about the load generator approach (tooling choice and why; Go-based loadgen is acceptable).
- Define scenario matrix with knobs:
  - events/sec
  - payload sizes
  - subscription counts
  - target failure rate / latency
  - duration
- Include exact commands for running smoke vs sustained vs soak tests (proposed commands are fine).
- Include how test results should be recorded (stdout summary, JSON artifact, Prometheus/Grafana snapshots, etc.).
- Include safety guardrails for local runs (resource limits, duration caps).

IMPORTANT:
- Keep the “Tighten the plan into … small tasks” section strictly to **4–9 tasks**.

End your doc with: READY FOR APPROVAL


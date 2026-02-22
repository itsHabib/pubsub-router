Phase: Performance Team Kickoff

We are running a Performance team with 3 teammates only:
1) Load Test Engineer → writes ONLY /docs/perf/LOADTEST_PLAN.md
2) Perf Telemetry / Observability Engineer → writes ONLY /docs/perf/TELEMETRY_PLAN.md
3) Performance Analyst → writes ONLY /docs/perf/PERF_PLAN.md

Context:
- System: Kafka-backed Pub/Sub router (Go)
- Admin API manages Topics + Subscriptions
- Ingest API publishes generic events to Kafka
- Delivery workers consume Kafka and push to subscriber gRPC targets with retries + DLQ
- Prometheus + Grafana + docker-compose
- Goal of this phase: define how we measure, generate load, and evaluate performance before implementation/optimization work

Rules:
- Everyone stays in PLAN MODE. No code changes.
- Everyone must follow /docs/TEMPLATE.md exactly.
- Each teammate writes ONLY their assigned doc under /docs/perf/.
- Each teammate must clearly ask for approval before any code is written.
- Keep the “Tighten the plan into … small tasks” section strictly to **4–9 tasks**.
- End with READY FOR APPROVAL.

Dependencies / inputs (treat as truth if present):
- /docs/arch/ARCH.md
- /docs/backend/ADMIN_API.md
- /docs/backend/INGEST_DELIVERY.md
- /docs/backend/DELIVERY_WORKER.md
- /docs/ops/METRICS.md
- /docs/ops/COMPOSE.md

Now spawn all three teammates using the role prompts I provide next.
Wait for all three docs to finish before doing any synthesis.


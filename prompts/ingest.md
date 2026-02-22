ROLE: Backend — Ingest + Kafka Routing + Push Delivery

Write ONLY to: /docs/backend/INGEST_DELIVERY.md
Do NOT edit any other files. Do NOT write code.

Inputs (treat as frozen truth):
- /docs/arch/ARCH.md (especially “Frozen decisions” section)
- /docs/backend/ADMIN_API.md (once available) for subscription schema

Project recap:
Kafka-backed Pub/Sub Router + Admin UI. Producers publish generic events (envelope + payload) to Ingest API. System routes into Kafka. Delivery workers push events to subscription targets (gRPC) with retries/backoff and DLQ. Prometheus + Grafana. docker-compose for everything. Backend in Go.

Your scope:
A) Ingest layer
- Ingest API spec (HTTP for MVP; note if gRPC streaming is deferred)
- Envelope validation rules (required fields, max sizes)
- Routing rules into Kafka: topic mapping, partition key strategy, headers
- Handling invalid events: reject vs quarantine topic
- Backpressure: what happens if Kafka is down/slow

B) Push delivery layer
- How workers discover subscriptions (poll admin API, watch endpoint, config version)
- Subscription → Kafka consumption strategy (consumer group naming, concurrency)
- Delivery to gRPC targets: expected method, timeouts, retries/backoff, DLQ behavior
- Attempt tracking: minimal viable approach (in-memory with dedupe? retry topic? local store?) — pick one and justify
- Failure behavior: target down, slow, partial failures
- Idempotency guidance: how consumers should handle duplicates; any optional idempotency key propagation

Instructions:
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- Be explicit about delivery semantics:
  - at-least-once, duplicates possible
  - ordering scope (per partition / per key / none)
- Provide a concrete minimal MVP design that is implementable without overbuilding:
  - Prefer simple: retries with bounded attempts + DLQ topic; store minimal attempt state.
- In “tests,” include at least one end-to-end integration test plan:
  publish → Kafka → delivery → mock gRPC receiver → metrics increment.
- In “benchmarks,” include ingest throughput and delivery throughput (even if small).
- Keep the “Tighten the plan into 4–7 small tasks” section strictly to 4–7 tasks.
- End the doc with: READY FOR APPROVAL


ROLE: Backend — Delivery Worker (Kafka Consumer → Push Delivery)

Write ONLY to: /docs/backend/DELIVERY_WORKER.md
Do NOT edit any other files. Do NOT write code.

Project: Kafka-backed Pub/Sub router (Go)
- Admin HTTP API manages Topics + Subscriptions (subscription includes gRPC target + retry/DLQ + enabled/disabled + optional filter)
- Ingest API publishes generic events → routed into Kafka
- Delivery workers consume Kafka and push events to subscription gRPC targets
- Prometheus metrics + Grafana dashboards
- docker-compose runs the stack

Inputs (treat as truth):
- /docs/arch/ARCH.md (or latest architecture doc)
- /docs/backend/ADMIN_API.md
- /docs/backend/INGEST_DELIVERY.md (if present; align with it)
- /docs/arch/API_CONTRACT.md (if present)

Your goal:
Design the Delivery Worker service/module that:
- discovers active subscriptions from the Admin API
- consumes events from Kafka for each subscription (or subscription-mapped consumer group strategy)
- pushes events to subscriber gRPC targets
- applies retries/backoff and DLQ policy
- emits metrics for success/failure/retries/latency/backlog signals

Scope (you own):
- subscription discovery/reload strategy (poll/watch/config versioning)
- Kafka consumer/group strategy for subscriptions
- gRPC delivery client behavior (timeouts, retryable vs non-retryable errors)
- retry scheduling/backoff and DLQ rules
- delivery worker concurrency + backpressure
- delivery metrics + test strategy for delivery behavior

Out of scope (do not redesign):
- Admin API CRUD semantics
- Ingest envelope schema (unless you are clarifying assumptions)
- Full UI behavior

Instructions:
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- Be explicit about delivery semantics:
  - at-least-once delivery
  - duplicates possible
  - ordering scope (per partition / per key / best effort)
- Define the minimal viable approach for retry + DLQ (simple and implementable first).
- Specify how the worker decides what is retryable vs terminal failure.
- Define how subscription config changes affect running workers (enable/disable, target change, retry policy change).
- Include a concrete gRPC target contract expectation (method shape / timeout expectations / status handling assumptions).
- In Tests, include:
  - golden path delivery
  - retry then success
  - DLQ after max attempts
  - disabled subscription receives no deliveries
  - target timeout / unavailable behavior
- In Benchmarks, include at least:
  - delivery throughput (msgs/sec)
  - p95 delivery latency under concurrent workers
- In Folder Structure, propose packages/modules for:
  - consumer loop
  - dispatcher
  - retry policy
  - dlq writer
  - grpc client
  - metrics
  - config/subscription cache

IMPORTANT:
- Keep the “Tighten the plan into … small tasks” section strictly to **4–9 tasks**.

End your doc with: READY FOR APPROVAL


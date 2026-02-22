ROLE: Architect / System Designer

Write ONLY to: /docs/arch/ARCH.md
Do NOT edit any other files. Do NOT write code.

Project: Kafka-backed Pub/Sub Router + Admin UI (Go)
- Admin UI + Admin HTTP API to create Topics and Subscriptions
- Subscription includes: topic, optional filter (attributes), target (gRPC endpoint/service), retry policy, DLQ policy, enabled/disabled
- Ingest API accepts generic event envelope + payload and routes to Kafka
- Delivery workers consume from Kafka and push events to subscription targets (gRPC) with retries + DLQ
- Observability: Prometheus + Grafana
- Local: docker-compose runs Kafka + services + Prometheus + Grafana (+ optional sample gRPC target)

Instructions:
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- Make the “big decisions” explicit and recommended:
  1) push delivery vs allowing clients to consume Kafka directly (recommend one for MVP)
  2) ingest via HTTP only vs also gRPC streaming (recommend one for MVP)
  3) how subscriptions map to Kafka (topic naming + partition key + consumer group strategy)
- Include an ASCII architecture diagram + component responsibilities.
- Define correctness invariants and delivery semantics (at-least-once, ordering scope, retries/backoff, DLQ).
- Propose folder/module boundaries for Go services (admin, ingest, delivery, shared libs).
- Keep the “Tighten the plan into 4–7 small tasks” section strictly to 4–7 tasks.
- End the doc with: READY FOR APPROVAL


ROLE: Test Infra — docker-compose + Fake gRPC Receiver + Metrics Assertions

Write ONLY to: /docs/test/INFRA_PLAN.md
Do NOT edit any other files. Do NOT write code.

Project: Kafka-backed Pub/Sub router (Go)
- Admin HTTP API manages Topics + Subscriptions
- Ingest API publishes events → Kafka
- (Planned) Delivery workers push to subscriber gRPC targets
- Prometheus + Grafana; docker-compose for everything

Inputs (treat as truth):
- /docs/arch/ARCH.md (or latest architecture doc)
- /docs/backend/ADMIN_API.md
- /docs/backend/INGEST_DELIVERY.md (if present)

Your goal:
Design the infra + harness components needed to run E2E tests repeatably:
- docker-compose e2e profile (Kafka + services + fake target + optional Prom/Grafana)
- fake gRPC receiver with failure knobs and inspection endpoints
- a way for tests to assert metrics moved (scrape /metrics directly or query Prometheus)

Instructions:
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- Specify docker-compose services, profiles, ports, volumes, healthchecks.
- Define fake receiver behavior precisely:
  - accepts deliveries via gRPC
  - can fail first N requests, always fail, delay N ms
  - records received events (in memory) and exposes an HTTP endpoint to query/reset state for tests
- Define how metrics assertions work:
  - scrape /metrics from services OR run Prometheus and query it

IMPORTANT:
- Keep the “Tighten the plan into … small tasks” section strictly to **4–9 tasks**.

End your doc with: READY FOR APPROVAL


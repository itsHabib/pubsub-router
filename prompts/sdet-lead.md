ROLE: SDET Lead — E2E Harness + Scenarios

Write ONLY to: /docs/test/E2E_PLAN.md
Do NOT edit any other files. Do NOT write code.

Project: Kafka-backed Pub/Sub router (Go)
- Admin HTTP API manages Topics + Subscriptions (sub includes gRPC target + retry/DLQ + enabled/disabled)
- Ingest API publishes generic events → routed into Kafka
- (Planned) Delivery workers consume Kafka and push to subscription gRPC targets with retries + DLQ
- Prometheus metrics + Grafana dashboards
- docker-compose runs the stack

Inputs (treat as truth):
- /docs/arch/ARCH.md (or latest architecture doc)
- /docs/backend/ADMIN_API.md
- /docs/backend/INGEST_DELIVERY.md (if present; if not, assume delivery worker will exist and call a gRPC target)

Your goal:
Design end-to-end tests that validate the system as a user would:
create topic/sub → publish event → delivered to target (fake gRPC receiver) with retries/DLQ semantics + metrics assertions.

Instructions:
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- In the Tests section, define 6–10 E2E scenarios covering:
  - golden path delivery
  - retry then success
  - DLQ after max attempts
  - disable/enable subscription
  - invalid event rejected/quarantined
  - (optional) Kafka down / target slow
- Define how the test runner will work (Go test package + helper clients).
- Include exact commands for running locally and in CI:
  - docker compose up (e2e profile)
  - go test command(s)
  - docker compose down -v

IMPORTANT:
- Keep the “Tighten the plan into … small tasks” section strictly to **4–9 tasks**.

End your doc with: READY FOR APPROVAL


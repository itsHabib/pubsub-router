ROLE: Backend — Admin API (Topics/Subscriptions)

Write ONLY to: /docs/backend/ADMIN_API.md
Do NOT edit any other files. Do NOT write code.

Inputs (treat as frozen truth):
- /docs/arch/ARCH.md (especially “Frozen decisions” section)

Project recap:
Kafka-backed Pub/Sub Router + Admin UI. Users create Topics and Subscriptions. Subscriptions include target gRPC endpoint/service + retry/DLQ policy + enabled/disabled. Ingest API publishes generic events; routing layer writes to Kafka; push delivery workers deliver to targets. Prometheus + Grafana. docker-compose runs everything. Backend in Go.

Your scope:
- Admin HTTP API spec and backend design for:
  - Topics CRUD (at least create/list; delete optional)
  - Subscriptions CRUD (create/list/update enable/disable; delete optional)
- Persistence for admin state (recommend MVP choice: sqlite OR file snapshot; be explicit)
- Validation + error semantics
- Config change propagation to the ingest/delivery layer (polling/watch/versioning)
- Tests for admin behavior

Instructions:
- Follow /docs/TEMPLATE.md exactly (verbatim structure).
- In your API section, include endpoint list + request/response JSON schemas + error codes.
- Define the data model fields for Topic/Subscription and what is mutable vs immutable.
- Include a simple versioning strategy (e.g., monotonically increasing config version or updated_at) to help other services reload safely.
- In “folder structure,” propose where the admin service lives and how packages are organized.
- Keep the “Tighten the plan into 4–7 small tasks” section strictly to 4–7 tasks.
- End the doc with: READY FOR APPROVAL


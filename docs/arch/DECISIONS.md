# /docs/arch/DECISIONS.md — Devil's Advocate / Scope Cop

> PLAN MODE. No code. 5-12 tasks. Ends with READY FOR APPROVAL.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router + Admin UI**.

**Goal:** build a **Go-based event routing system** in which we **accept generic events via HTTP, route them through Kafka, and push-deliver them to gRPC subscription targets with retries, DLQ, and an Admin UI for managing topics and subscriptions**.

### Role + Scope (fill in)
- **Role:** Devil's Advocate / Scope Cop
- **Scope:** Identify scope traps, force clarity on ambiguous decisions, prevent overbuild. I own the decision log and risk register. I do NOT own implementation, API design, or architecture diagrams.
- **File you will write:** `/docs/arch/DECISIONS.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- FR1: Admin UI + HTTP API to CRUD Topics and Subscriptions (with filter, target, retry policy, DLQ policy, enabled/disabled)
- FR2: Ingest API accepts a generic event envelope + payload and routes to Kafka
- FR3: Delivery workers consume from Kafka and push events to subscription targets (gRPC) with retries + DLQ
- FR4: Observability via Prometheus metrics + Grafana dashboards
- FR5: Local dev via docker-compose for the full stack
- Tests required: unit + integration (publish -> Kafka -> deliver -> observe)
- Metrics required: Prometheus + Grafana

## Non-Functional Requirements
- Language/runtime: Go for all backend services
- Local dev: docker-compose brings up everything (Kafka, services, Prometheus, Grafana)
- Observability: `/metrics` endpoints + dashboards
- Safety: clear failure behavior, retries with backoff, DLQ for exhausted retries
- Documentation: README + CLAUDE.md + EXPLAIN.md contributions
- Performance: benchmarks for ingest and delivery critical paths

---

## Assumptions / System Model
- Deployment environment: local docker-compose; k8s is explicitly out of scope for MVP
- Failure modes: process crash, Kafka unavailable, network timeout, bad inputs, target unavailable
- Delivery guarantees: at-least-once; duplicates possible; ordering within a single Kafka partition only
- Multi-tenancy: none for MVP; no tenant field, no isolation

---

## Data Model (as relevant to your role)

The Devil's Advocate does not own the data model, but flags the following traps:

- **Topic**: Keep it thin. `id, name, created_at`. Do NOT add `partitions` or `retention` as user-configurable fields in MVP. Let Kafka defaults handle it. Adding configurable partitions means you need a Kafka admin client, partition rebalancing logic, and validation -- that is a week of work disguised as a config field.
- **Subscription**: `id, topic_id, filter (map[string]string), target (string — gRPC address), retry_max_attempts (int), retry_backoff_ms (int), dlq_topic (string), enabled (bool), created_at, updated_at`. Do NOT add: ordering keys, batching config, authentication/mTLS config, or transformation rules. Each of those is a project unto itself.
- **Event Envelope**: `id, type, source, subject, time, attributes (map[string]string), payload (bytes), content_type`. Do NOT add: schema validation, schema registry integration, or payload transformation. Those are v2.

Validation rules:
- Topic name: alphanumeric + hyphens, 3-128 chars, unique
- Subscription filter: simple equality match on attributes only (no regex, no OR, no nested)
- Event envelope: `id` and `type` required; `payload` required; everything else optional

Versioning strategy: none for MVP. Config is mutable. No audit log. No versioned snapshots. Add versioning in v2 if config drift becomes a problem.

Minimal persistence: see Decision D3 below.

---

## APIs (as relevant to your role)

The Devil's Advocate does not own API design, but flags:

### Admin API — Keep it boring
- `POST /topics` — create only. No update. No delete in MVP (deleting a topic with active subscriptions is a landmine).
- `GET /topics` — list all. No pagination in MVP (you will not have 10,000 topics in local dev).
- `POST /subscriptions` — create
- `GET /subscriptions` — list all, optionally filter by topic
- `PATCH /subscriptions/{id}` — update enabled/disabled, target, retry config. No topic change (that is a new subscription).
- `DELETE /subscriptions/{id}` — soft-disable, not hard delete in MVP

### Ingest API — One endpoint, synchronous
- `POST /events` — synchronous publish to Kafka, return success/failure. See Decision D2.

### Delivery Target Contract — Keep it dead simple
- Single unary gRPC method: `Deliver(DeliveryRequest) -> DeliveryResponse`
- Response: `ack` or `nack` with optional reason string
- Timeout: 5s hard default. Not configurable in MVP.

---

## Architecture / Component Boundaries (as relevant)

Not my primary scope, but the following scope traps exist in the architecture:

- **Config propagation**: Do NOT build a watch/push system. Delivery workers poll the admin service (or read from the same DB) on a 10-30s interval. A push-based config propagation system is a distributed systems problem that will eat a week.
- **Concurrency model**: One goroutine per Kafka partition per subscription. Do NOT build a generic worker pool framework. Do NOT add rate limiting in MVP (that is its own feature).
- **Backpressure**: If a target is slow, the Kafka consumer will naturally slow down (consumer lag increases). Do NOT build a custom backpressure mechanism. Kafka IS the backpressure mechanism.

---

## Correctness Invariants (must be explicit)
- A subscription marked `enabled=false` receives no deliveries.
- Delivery is at-least-once: duplicates possible; consumers must be idempotent.
- Retry attempts never exceed `max_attempts`; then message goes to DLQ topic.
- Invalid events (missing required fields) are rejected synchronously at ingest with 400.
- Filter matching is exact string equality on attributes; no partial matching, no regex.
- A topic must exist before a subscription can reference it.

---

## Tests
- Unit tests: filter matching logic, event envelope validation, retry backoff calculation
- Integration tests: docker-compose full path (publish event -> Kafka -> delivery worker -> mock gRPC target -> verify receipt)
- Integration tests: DLQ path (target always nacks -> verify message lands in DLQ topic after max retries)
- Failure injection: Kafka unavailable at ingest time -> verify 503 returned
- Failure injection: target unreachable -> verify retries happen with backoff

Commands:
- `go test ./...`
- `go test ./... -run TestIntegration` (with docker-compose up)
- `go test ./... -bench . -benchmem`

---

## Benchmarks + "Success"
- Ingest throughput: >= 5k events/s on a single node locally (Kafka is the bottleneck, not our code)
- Publish latency: p95 < 50ms (dominated by Kafka produce latency)
- Delivery latency (end-to-end, publish to target receipt): p95 < 500ms under light load

These are sanity checks, not SLAs. If we miss them, investigate before optimizing.

---

# Top 5 Scope Traps

These are features that sound like a one-liner but are actually multi-day efforts. Each one is deferred to v2.

### Trap 1: Subscription Filters Beyond Exact Match
**Sounds like:** "Just add regex support for filters"
**Actually is:** A query engine. Regex matching on every event for every subscription means O(subscriptions * attributes) regex evaluations per event. Plus: how do you test regex correctness? How do you report "your regex is invalid" to the user? How do you handle catastrophic backtracking?
**MVP:** Exact string equality on attribute keys/values only. `attributes["env"] == "prod"`. Nothing else.
**Defer to v2:** Regex, prefix match, OR logic, nested attribute access, CEL expressions.

### Trap 2: Configurable Kafka Topic Settings (Partitions, Retention, Replication)
**Sounds like:** "Just expose partition count in the Admin UI"
**Actually is:** Kafka admin client integration, validation that partition count can only go up not down, rebalancing implications, retention policy changes requiring topic-level config overrides, replication factor changes requiring broker awareness.
**MVP:** All Kafka topics use cluster defaults. Topic creation is `kafka-topics --create --topic {name}` with defaults. Period.
**Defer to v2:** User-configurable partitions, retention, compaction, replication.

### Trap 3: Ordered Delivery
**Sounds like:** "Just deliver events in order"
**Actually is:** Ordering requires: single partition per ordering key, consumer group assignment stability, head-of-line blocking when a single message fails (do you block the partition or skip?), and a definition of "order" (publish order? event time order?). Each answer spawns more questions.
**MVP:** No ordering guarantees beyond what Kafka gives you per-partition. Document this. Do not promise more.
**Defer to v2:** Ordering keys, single-partition routing, head-of-line blocking policy.

### Trap 4: Authentication/Authorization on Target Delivery
**Sounds like:** "Just add an auth token to the gRPC call"
**Actually is:** Where do you store the token? How do you rotate it? mTLS? OAuth2 client credentials flow? Per-subscription auth config? Secret management? This is an entire auth subsystem.
**MVP:** Delivery targets are plain gRPC, no auth. Targets are assumed to be on a trusted network (localhost/docker network).
**Defer to v2:** Per-subscription auth config, secret storage, mTLS, OAuth2.

### Trap 5: Admin UI Beyond CRUD
**Sounds like:** "Just add a dashboard showing delivery status"
**Actually is:** Real-time delivery status requires: storing delivery attempt state (per event per subscription), a query API for that state, pagination, time-range filtering, and a WebSocket or polling UI. That is a full observability product.
**MVP:** Admin UI does CRUD for topics and subscriptions. Show subscription list with enabled/disabled status. That is it. Use Grafana for all operational visibility.
**Defer to v2:** Delivery attempt history UI, event trace view, subscription health dashboard.

---

# Top 3 Risks/Unknowns + <15 Minute Validations

### Risk 1: Kafka consumer group rebalancing disrupts delivery during subscription changes
**Unknown:** When a new subscription is created or a delivery worker restarts, does Kafka consumer group rebalancing cause duplicate deliveries or stalls?
**Validation (<15 min):** Write a minimal Go program with `segmentio/kafka-go` or `confluent-kafka-go` that joins a consumer group, consumes 100 messages, then triggers a rebalance (start a second consumer). Observe: how long does rebalance take? Are messages duplicated? This takes 10 minutes with docker-compose and a single Kafka broker.

### Risk 2: gRPC delivery timeout behavior under load
**Unknown:** When a target is slow (e.g., 4.9s on a 5s timeout), does the delivery worker handle this gracefully? Does it pile up goroutines? Does context cancellation propagate correctly?
**Validation (<15 min):** Write a mock gRPC server that sleeps for a configurable duration. Fire 50 concurrent delivery calls with a 5s timeout. Observe: goroutine count, memory, context cancellation behavior. 10 minutes.

### Risk 3: SQLite under concurrent writes from multiple workers
**Unknown:** If we choose SQLite for config persistence (Decision D3), can multiple delivery workers read config concurrently without lock contention?
**Validation (<15 min):** Write a Go program that opens an SQLite DB with WAL mode, spawns 10 goroutines reading and 1 goroutine writing, measures throughput and error rate. 10 minutes. If contention is bad, fall back to in-memory + JSON snapshot.

---

# Decision Log

## D1: Push Delivery vs Direct Kafka Consumption by Targets

| Option | Pros | Cons |
|--------|------|------|
| **A: Push delivery (workers push to targets via gRPC)** | Targets don't need Kafka client libraries; decouples targets from Kafka; central retry/DLQ logic; subscription management is centralized | Extra hop adds latency; delivery workers are a scaling bottleneck; we own reliability of push |
| **B: Direct Kafka consumption (targets consume from Kafka directly)** | Lower latency; no middle-man; targets control their own consumption rate | Every target needs a Kafka client; filter logic must be in every consumer; no centralized retry/DLQ; subscription management is scattered |

**Recommendation: Option A (Push delivery).** The entire value proposition of this system is centralized subscription management, filtering, retries, and DLQ. Direct consumption defeats the purpose. The extra hop latency (< 50ms) is acceptable for MVP.

## D2: HTTP Ingest vs gRPC Streaming Ingest

| Option | Pros | Cons |
|--------|------|------|
| **A: HTTP ingest (`POST /events`)** | Simple; curl-testable; no client library needed; easy to load-test; works with any language | Per-request overhead; no streaming; connection-per-publish |
| **B: gRPC streaming ingest** | Higher throughput; persistent connection; backpressure via flow control | Requires gRPC client; harder to test manually; streaming error semantics are complex (what does "one message in a stream failed" mean?); overkill for MVP |
| **C: Both** | Flexibility | Two code paths to maintain; two sets of tests; two sets of bugs |

**Recommendation: Option A (HTTP only).** For MVP, simplicity wins. gRPC streaming is a performance optimization for v2 when we have proven the system works and need higher throughput. HTTP is curl-testable, which accelerates development and debugging.

## D3: Persistence for Subscriptions/Config

| Option | Pros | Cons |
|--------|------|------|
| **A: In-memory + JSON snapshot to disk** | Dead simple; no dependencies; fast reads; easy to debug (cat the JSON file) | Lose data if snapshot write fails; no query capability; concurrent access from multiple processes requires file locking or single-writer |
| **B: SQLite** | Real queries; ACID; single-file deployment; Go has mature drivers (`modernc.org/sqlite` for pure Go) | Slightly more complex setup; WAL mode needed for concurrent reads; not as trivially inspectable; migration management |
| **C: PostgreSQL** | Full-featured; concurrent access; familiar | Another container in docker-compose; heavyweight for config storage; connection management |

**Recommendation: Option B (SQLite).** In-memory + snapshot (Option A) breaks as soon as you have more than one process reading config (delivery workers need subscription config). PostgreSQL (Option C) is overkill for what is essentially a config store with < 1000 rows. SQLite with WAL mode gives us real queries, ACID, and concurrent read access from multiple processes, with zero additional infrastructure. Use `modernc.org/sqlite` for a pure-Go driver (no CGo). Validate Risk 3 above before committing.

## D4: Retries/DLQ Minimal Viable Approach

| Option | Pros | Cons |
|--------|------|------|
| **A: Inline retry with exponential backoff, then produce to DLQ topic** | Simple; no external state; retry loop is just a for-loop with sleep; DLQ is just another Kafka topic | Retries block the consumer (head-of-line blocking within a partition); long retry chains increase consumer lag |
| **B: Retry via separate retry topics (Kafka-native retry)** | No head-of-line blocking; retries are decoupled from main consumption | Multiple topics per subscription (retry-1, retry-2, ..., dlq); topic sprawl; complex consumer group management |
| **C: External retry queue (Redis, DB-backed)** | Full control over retry scheduling; no head-of-line blocking | Another dependency; state management; consistency between retry store and Kafka offsets |

**Recommendation: Option A (Inline retry + DLQ topic).** For MVP, a simple for-loop with exponential backoff (`backoff_ms * 2^attempt`) is sufficient. Max attempts default to 3. After exhaustion, produce the failed message to a DLQ topic named `{original_topic}.dlq`. Yes, this causes head-of-line blocking within a partition. For MVP with light load, this is acceptable. Option B is the v2 upgrade path if head-of-line blocking becomes a problem.

---

# Please produce (no code yet):

## 1) Recommended API Surface

See the APIs section above. Summary:
- Admin: 5 endpoints (create topic, list topics, create subscription, list subscriptions, update subscription)
- Ingest: 1 endpoint (`POST /events`)
- Delivery target contract: 1 gRPC method (`Deliver`)
- Health/metrics: `/healthz` and `/metrics` on each service

## 2) Folder Structure

```
/
├── cmd/
│   ├── admin/          # Admin API + UI server
│   ├── ingest/         # Ingest API server
│   └── delivery/       # Delivery worker
├── internal/
│   ├── admin/          # Admin business logic + handlers
│   ├── ingest/         # Ingest validation + Kafka producer
│   ├── delivery/       # Consumer + delivery + retry logic
│   ├── model/          # Shared types (Topic, Subscription, Event)
│   ├── store/          # SQLite persistence layer
│   ├── kafka/          # Kafka client wrappers
│   └── proto/          # gRPC proto definitions + generated code
├── web/                # Admin UI static assets (HTML/JS/CSS)
├── deployments/
│   └── docker-compose.yml
├── docs/
│   ├── TEMPLATE.md
│   └── arch/
│       └── DECISIONS.md  # (this file)
├── CLAUDE.md
├── EXPLAIN.md
└── README.md
```

**Ownership note:** This is the Devil's Advocate recommendation. The architect owns the final folder structure.

## 3) Step-by-step task plan

See "Tighten the plan" section below.

## 4) Benchmark plan + what "success" looks like

- **Ingest benchmark:** Publish 10,000 events via HTTP, measure throughput (events/s) and p95 latency. Success: >= 5k events/s, p95 < 50ms.
- **Delivery benchmark:** Consume and deliver 10,000 events to a mock gRPC target. Success: >= 5k events/s delivered, p95 end-to-end < 500ms.
- **Command:** `go test ./... -bench . -benchmem -benchtime 10s`
- If benchmarks fail: profile first, optimize second. Do not pre-optimize.

---

# Tighten the plan into 5-12 small tasks (STRICT)

### Task 1: Scaffold + Data Model + SQLite Store
- **Outcome:** Go module initialized, folder structure created, SQLite store with CRUD for Topics and Subscriptions, unit tests passing.
- **Files to create/modify:** `go.mod`, `go.sum`, `internal/model/types.go`, `internal/store/sqlite.go`, `internal/store/sqlite_test.go`
- **Verification:** `go test ./internal/store/...` — all pass
- **Commit message:** `feat: scaffold project and implement SQLite config store`

### Task 2: Admin HTTP API + Basic UI
- **Outcome:** Admin API serving CRUD endpoints for topics/subscriptions. Minimal HTML/JS UI that calls the API. Integration test with httptest.
- **Files to create/modify:** `cmd/admin/main.go`, `internal/admin/handlers.go`, `internal/admin/handlers_test.go`, `web/index.html`, `web/app.js`
- **Verification:** `go test ./internal/admin/...` + manually `curl` endpoints
- **Commit message:** `feat: admin HTTP API and basic web UI for topics/subscriptions`

### Task 3: Ingest API + Kafka Producer
- **Outcome:** HTTP endpoint accepts event envelope, validates it, produces to Kafka. Unit tests for validation. Integration test with testcontainers or docker-compose Kafka.
- **Files to create/modify:** `cmd/ingest/main.go`, `internal/ingest/handler.go`, `internal/ingest/handler_test.go`, `internal/kafka/producer.go`
- **Verification:** `go test ./internal/ingest/...` + integration test with Kafka running
- **Commit message:** `feat: ingest HTTP API with Kafka producer`

### Task 4: Delivery Worker + gRPC Push + Retry/DLQ
- **Outcome:** Worker consumes from Kafka, matches subscriptions via filter, delivers to gRPC targets, retries with backoff, produces to DLQ on exhaustion. Unit tests for filter matching and retry logic. Integration test with mock gRPC target.
- **Files to create/modify:** `cmd/delivery/main.go`, `internal/delivery/worker.go`, `internal/delivery/worker_test.go`, `internal/delivery/filter.go`, `internal/delivery/filter_test.go`, `internal/proto/delivery.proto`, generated gRPC code
- **Verification:** `go test ./internal/delivery/...` + integration test: publish event -> delivery to mock target
- **Commit message:** `feat: delivery worker with gRPC push, retries, and DLQ`

### Task 5: Docker-Compose + End-to-End Integration
- **Outcome:** Single `docker-compose up` brings up Kafka, Zookeeper (or KRaft), Admin, Ingest, Delivery, Prometheus, Grafana. End-to-end test script: create topic, create subscription, publish event, verify delivery.
- **Files to create/modify:** `deployments/docker-compose.yml`, `Dockerfile` (multi-stage), `scripts/e2e-test.sh`
- **Verification:** `docker-compose up -d && ./scripts/e2e-test.sh` — exits 0
- **Commit message:** `feat: docker-compose stack with end-to-end integration test`

### Task 6: Prometheus Metrics + Grafana Dashboard
- **Outcome:** Each service exposes `/metrics`. Key metrics: `events_published_total`, `events_delivered_total`, `delivery_retries_total`, `delivery_dlq_total`, `delivery_latency_seconds`. Grafana dashboard JSON provisioned via docker-compose.
- **Files to create/modify:** metrics instrumentation across handlers/workers, `deployments/grafana/dashboards/pubsub.json`, `deployments/prometheus/prometheus.yml`
- **Verification:** `curl http://localhost:PORT/metrics` shows expected metrics; Grafana dashboard loads
- **Commit message:** `feat: Prometheus metrics and Grafana dashboard`

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Devil's Advocate / Scope Cop

### Coding Style Rules
- No feature creep: if it is not in the task plan, do not build it
- Filters are exact string match only. Do not add regex, prefix, OR, or any other matching
- Kafka topics use cluster defaults. Do not add partition/retention/replication configuration
- Delivery targets are plain gRPC, no auth. Do not add mTLS, OAuth, or token management
- Admin UI is CRUD only. No operational dashboards (use Grafana)

### Dev Commands
- `go test ./...` — run all unit tests
- `docker-compose -f deployments/docker-compose.yml up -d` — start full stack
- `./scripts/e2e-test.sh` — run end-to-end integration test
- `go test ./... -bench . -benchmem` — run benchmarks

### Before You Commit Checklist
- [ ] `go test ./...` passes
- [ ] `go vet ./...` clean
- [ ] No new dependencies added without justification
- [ ] No scope creep: feature is in the task plan
- [ ] No TODO comments that defer complexity (either do it now or cut it from MVP)

### Guardrails
- Do not add configuration options that require Kafka admin client operations
- Do not add delivery ordering guarantees
- Do not add per-subscription authentication
- Do not add event schema validation or schema registry integration
- Do not store delivery attempt history (use metrics/logs instead)
- If you find yourself writing more than 50 lines for a "small" feature, stop and re-evaluate scope

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Devil's Advocate / Scope Cop

### Flow / Architecture
- Events flow: HTTP ingest -> Kafka topic -> delivery worker -> gRPC target
- Config flow: Admin UI -> Admin API -> SQLite -> delivery workers (poll)
- Failure flow: delivery failure -> retry with exponential backoff -> DLQ topic after max attempts

### Key Engineering Decisions + Tradeoffs
- Push delivery (not direct Kafka consumption) to centralize subscription logic
- HTTP-only ingest (no gRPC streaming) for simplicity and testability
- SQLite for config (not Postgres, not in-memory) for simplicity with real queries
- Inline retry + DLQ topic (not retry topics, not external queue) to minimize complexity
- Exact-match filters only (not regex) to avoid a query engine

### Limits of MVP + Next Steps
- No ordering guarantees beyond Kafka partition ordering
- No authentication on delivery targets
- No configurable Kafka topic settings
- No delivery attempt history in the UI (use Grafana/logs)
- No event schema validation
- Head-of-line blocking during retries (acceptable at MVP scale)
- v2 candidates: gRPC streaming ingest, retry topics, filter expressions, target auth, ordering keys

### How to Run Locally + How to Validate
- `docker-compose up` starts everything
- Admin UI at `http://localhost:PORT`
- Create a topic, create a subscription pointing to a test gRPC target, publish an event, verify delivery
- Grafana at `http://localhost:3000` for operational visibility
- `./scripts/e2e-test.sh` for automated validation

---

## READY FOR APPROVAL

# /docs/backend/ADMIN_API.md -- Admin API (Topics/Subscriptions) Backend Plan

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **5-12 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **message routing system** in which we **accept generic event envelopes via HTTP, route them through Kafka topics, and deliver them to subscriber endpoints (gRPC) with retries, DLQ, and full observability -- all manageable through an Admin UI and API**.

### Role + Scope (fill in)
- **Role:** Backend Admin API
- **Scope:** Admin HTTP API for Topics and Subscriptions CRUD, SQLite persistence for admin state, validation and error semantics, config change propagation to ingest/delivery layers, and tests for admin behavior. I do NOT own the Ingest service, Delivery service, Kafka consumer logic, gRPC delivery, Frontend UI, or docker-compose/infrastructure.
- **File you will write:** `/docs/backend/ADMIN_API.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** HTTP API to create, list, and optionally delete Topics. Creating a topic also creates the corresponding Kafka topic (`pubsub.<name>`).
- **FR2:** HTTP API to create, list, update (including enable/disable), and optionally delete Subscriptions. A subscription binds a topic to a gRPC target endpoint with optional attribute filters, retry policy, and DLQ policy.
- **FR3:** Validation of all inputs with clear error responses (400 for validation, 404 for not found, 409 for conflicts).
- **FR4:** SQLite-backed persistence with WAL mode for concurrent reads from ingest/delivery services.
- **FR5:** Config versioning via a monotonically increasing `config_version` counter so other services can detect changes efficiently.
- **FR6:** Health endpoint (`GET /healthz`) and Prometheus metrics endpoint (`GET /metrics`).
- **Tests required:** unit tests for handler logic, store/repository layer, validation, and Kafka admin operations.
- **Metrics required:** Prometheus counters for API request count (by method, status), request latency histogram, and active topic/subscription gauges.

## Non-Functional Requirements
- Language/runtime: **Go 1.22+**.
- Local dev: docker-compose brings up everything (admin service depends on Kafka being available).
- Observability: `/metrics` + `/healthz` on the admin service.
- Safety: idempotent operations where appropriate; topic deletion blocked if subscriptions exist; no cascading deletes.
- Documentation: README + CLAUDE.md + EXPLAIN.md contributions.
- Performance: N/A for admin API -- not on the critical path. Correctness and clarity matter more.

---

## Assumptions / System Model
- **Deployment environment:** local docker-compose for MVP; Kubernetes optional for later.
- **Failure modes:** SQLite write failure (disk full, lock contention) returns 500; Kafka admin client failure (broker down) returns 503 on topic create/delete; invalid input returns 400.
- **Delivery guarantees:** not directly applicable to admin API; admin state is authoritative and persisted in SQLite.
- **Multi-tenancy:** none for MVP.
- **Frozen decisions from ARCH.md:** SQLite for persistence, `pubsub.<name>` Kafka topic prefix, `sub-<id>` consumer group prefix, polling-based config propagation (5s), `net/http` stdlib for HTTP, `franz-go` for Kafka, `go-sqlite3` with WAL mode.

---

## Data Model (as relevant to your role)

### Topic
| Field | Type | Mutable | Notes |
|-------|------|---------|-------|
| id | string (UUID) | no | primary key, assigned at creation |
| name | string | no | unique, lowercase alphanumeric + hyphens, 3-128 chars |
| partitions | int | no | default 6; set at creation, immutable |
| retention_hours | int | no | default 168 (7 days); immutable for MVP |
| created_at | timestamp (RFC3339) | no | assigned at creation |

### Subscription
| Field | Type | Mutable | Notes |
|-------|------|---------|-------|
| id | string (UUID) | no | primary key, assigned at creation |
| name | string | no | unique, lowercase alphanumeric + hyphens, 3-128 chars |
| topic_id | string (UUID) | no | FK to Topic; immutable after creation |
| filter | JSON object (map[string]string) | yes | optional; AND match against event `attributes` |
| target_endpoint | string | yes | gRPC address, e.g. `grpc://order-service:50051` |
| target_method | string | yes | fully-qualified gRPC method, e.g. `target.v1.EventReceiver/ReceiveEvent` |
| retry_max_attempts | int | yes | default 5 |
| retry_initial_backoff_ms | int | yes | default 500 |
| retry_max_backoff_ms | int | yes | default 30000 |
| retry_backoff_multiplier | float | yes | default 2.0 |
| dlq_enabled | bool | yes | default true |
| enabled | bool | yes | default true |
| created_at | timestamp (RFC3339) | no | assigned at creation |
| updated_at | timestamp (RFC3339) | auto | updated on every mutation |

### Config Version
| Field | Type | Notes |
|-------|------|-------|
| config_version | int64 | global monotonically increasing counter; incremented on any topic/subscription create, update, or delete |
| updated_at | timestamp (RFC3339) | when the last change occurred |

Stored as a single row in a `config_meta` table. Other services poll `GET /v1/admin/config/version` and compare to their cached version. If changed, they reload the full topic/subscription list.

### Validation Rules
- Topic name: `^[a-z][a-z0-9-]{2,127}$`
- Subscription name: `^[a-z][a-z0-9-]{2,127}$`
- Target endpoint: must parse as valid URI with scheme `grpc://` or `grpcs://`.
- `topic_id` on subscription create: must reference an existing topic.
- `retry_max_attempts`: 1-20.
- `retry_initial_backoff_ms`: 100-60000.
- `retry_max_backoff_ms`: must be >= `retry_initial_backoff_ms`, max 300000.
- `retry_backoff_multiplier`: 1.0-10.0.
- Filter keys and values: non-empty strings, max 64 chars each, max 10 filter entries.

### Persistence (MVP)
- **SQLite** with WAL mode enabled (allows concurrent readers while one writer holds the lock).
- Database file: `data/admin.db` (configurable via `ADMIN_DB_PATH` env var).
- Tables: `topics`, `subscriptions`, `config_meta`.
- On startup: auto-migrate schema (create tables if not exist).
- No ORM; use raw SQL with `database/sql` and `go-sqlite3` driver.

---

## APIs (as relevant to your role)

### Admin API

Base path: `/v1/admin`

#### Topics

**POST /v1/admin/topics** -- Create a topic

Request:
```json
{
  "name": "orders",
  "partitions": 6,
  "retention_hours": 168
}
```
- `name` required. `partitions` and `retention_hours` optional (defaults: 6, 168).

Response `201 Created`:
```json
{
  "topic": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "orders",
    "partitions": 6,
    "retention_hours": 168,
    "created_at": "2026-02-20T10:00:00Z"
  }
}
```

Errors:
- `400` -- validation failure (bad name, invalid partitions value)
- `409` -- topic with same name already exists
- `503` -- Kafka admin client failed to create topic

---

**GET /v1/admin/topics** -- List all topics

Response `200 OK`:
```json
{
  "topics": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "name": "orders",
      "partitions": 6,
      "retention_hours": 168,
      "created_at": "2026-02-20T10:00:00Z"
    }
  ]
}
```

---

**GET /v1/admin/topics/{id}** -- Get a single topic

Response `200 OK`:
```json
{
  "topic": { ... }
}
```

Errors:
- `404` -- topic not found

---

**DELETE /v1/admin/topics/{id}** -- Delete a topic

Response `204 No Content`.

Errors:
- `404` -- topic not found
- `409` -- topic has active subscriptions (must delete subscriptions first)
- `503` -- Kafka admin client failed to delete topic

---

#### Subscriptions

**POST /v1/admin/subscriptions** -- Create a subscription

Request:
```json
{
  "name": "orders-to-billing",
  "topic_id": "550e8400-e29b-41d4-a716-446655440000",
  "filter": {"env": "prod"},
  "target_endpoint": "grpc://billing-service:50051",
  "target_method": "target.v1.EventReceiver/ReceiveEvent",
  "retry_max_attempts": 5,
  "retry_initial_backoff_ms": 500,
  "retry_max_backoff_ms": 30000,
  "retry_backoff_multiplier": 2.0,
  "dlq_enabled": true,
  "enabled": true
}
```
- `name`, `topic_id`, `target_endpoint`, `target_method` required. All others optional with defaults.

Response `201 Created`:
```json
{
  "subscription": {
    "id": "660e8400-e29b-41d4-a716-446655440001",
    "name": "orders-to-billing",
    "topic_id": "550e8400-e29b-41d4-a716-446655440000",
    "filter": {"env": "prod"},
    "target_endpoint": "grpc://billing-service:50051",
    "target_method": "target.v1.EventReceiver/ReceiveEvent",
    "retry_max_attempts": 5,
    "retry_initial_backoff_ms": 500,
    "retry_max_backoff_ms": 30000,
    "retry_backoff_multiplier": 2.0,
    "dlq_enabled": true,
    "enabled": true,
    "created_at": "2026-02-20T10:05:00Z",
    "updated_at": "2026-02-20T10:05:00Z"
  }
}
```

Errors:
- `400` -- validation failure
- `404` -- referenced `topic_id` does not exist
- `409` -- subscription with same name already exists

---

**GET /v1/admin/subscriptions** -- List subscriptions

Query parameters:
- `topic_id` (optional) -- filter by topic

Response `200 OK`:
```json
{
  "subscriptions": [ ... ]
}
```

---

**GET /v1/admin/subscriptions/{id}** -- Get a single subscription

Response `200 OK`:
```json
{
  "subscription": { ... }
}
```

Errors:
- `404` -- subscription not found

---

**PATCH /v1/admin/subscriptions/{id}** -- Update a subscription

Request (partial update -- only include fields to change):
```json
{
  "enabled": false
}
```

Mutable fields: `filter`, `target_endpoint`, `target_method`, `retry_max_attempts`, `retry_initial_backoff_ms`, `retry_max_backoff_ms`, `retry_backoff_multiplier`, `dlq_enabled`, `enabled`.

Immutable fields (rejected if present): `name`, `topic_id`.

Response `200 OK`:
```json
{
  "subscription": { ... }
}
```

Errors:
- `400` -- validation failure or attempt to change immutable field
- `404` -- subscription not found

---

**DELETE /v1/admin/subscriptions/{id}** -- Delete a subscription

Response `204 No Content`.

Errors:
- `404` -- subscription not found

---

#### Config Version

**GET /v1/admin/config/version** -- Get current config version

Response `200 OK`:
```json
{
  "config_version": 42,
  "updated_at": "2026-02-20T10:05:00Z"
}
```

This endpoint is polled by ingest and delivery services every 5 seconds to detect configuration changes. Lightweight; reads a single row from SQLite.

---

#### Health and Metrics

**GET /healthz** -- Health check

Response `200 OK`:
```json
{
  "status": "ok"
}
```

**GET /metrics** -- Prometheus metrics (standard `promhttp.Handler`)

---

### Error Response Format

All error responses use a consistent JSON structure:
```json
{
  "error": "SHORT_CODE",
  "message": "Human-readable description of the error",
  "details": {}
}
```

Error codes:
| HTTP Status | Error Code | When |
|-------------|------------|------|
| 400 | `VALIDATION_ERROR` | Invalid input (details contains field-level errors) |
| 404 | `NOT_FOUND` | Resource does not exist |
| 409 | `CONFLICT` | Duplicate name or topic has subscriptions |
| 500 | `INTERNAL_ERROR` | Unexpected server error |
| 503 | `SERVICE_UNAVAILABLE` | Kafka broker unreachable |

---

## Architecture / Component Boundaries (as relevant)

### Components I Own

**Admin Service (:8080)**
- HTTP server using `net/http` stdlib with a `ServeMux` router.
- Handler layer: parses requests, calls store, returns JSON responses.
- Store layer: SQLite repository with transactional writes. Increments `config_version` on every mutation.
- Kafka admin layer: thin wrapper around `franz-go` admin client for creating/deleting Kafka topics.
- Serves embedded static UI files (UI is owned by Frontend team; admin service just embeds and serves them).
- Exposes `/healthz` and `/metrics`.

### Config Change Propagation

The admin service is the single source of truth for topic and subscription config. Other services detect changes via:

1. **Polling `GET /v1/admin/config/version`** every 5 seconds.
2. If `config_version` has increased since last check, the service fetches the full topic/subscription list via `GET /v1/admin/topics` and `GET /v1/admin/subscriptions`.
3. The service diffs against its in-memory cache and applies changes (e.g., delivery service starts/stops consumer goroutines).

This approach is simple and avoids event bus complexity. The max staleness is 5 seconds, which is acceptable for MVP.

### Concurrency Model

- Admin service handles HTTP requests concurrently via Go's default `net/http` server (goroutine per request).
- SQLite writes are serialized by the database lock; reads are concurrent via WAL mode.
- No background goroutines needed in the admin service itself (it is a stateless HTTP server backed by SQLite + Kafka admin client).

---

## Correctness Invariants (must be explicit)

1. **Topic name uniqueness.** Two topics cannot share the same name. Enforced by a UNIQUE constraint in SQLite and checked before Kafka topic creation. Test: create topic, attempt duplicate, verify 409.

2. **Subscription name uniqueness.** Two subscriptions cannot share the same name. Enforced by UNIQUE constraint. Test: create subscription, attempt duplicate, verify 409.

3. **Topic deletion blocked if subscriptions exist.** Prevents orphaned subscriptions and dangling consumer groups. Test: create topic + subscription, attempt delete topic, verify 409.

4. **Subscription references valid topic.** Creating a subscription with a non-existent `topic_id` returns 404. Test: POST subscription with bad topic_id, verify 404.

5. **Immutable fields cannot be changed.** PATCH on `name` or `topic_id` returns 400. Test: PATCH subscription with `name` in body, verify 400.

6. **Config version increments on every mutation.** Every successful create, update, or delete increments the global `config_version`. Test: record version, perform mutation, verify version incremented by exactly 1.

7. **Enabling an already-enabled subscription is a no-op 200.** Idempotent toggle. Test: enable an enabled subscription, verify 200 with no state change.

8. **Validation rejects bad input.** Invalid topic names, out-of-range retry values, malformed target endpoints all return 400 with field-level details. Test: send invalid payloads for each field, verify 400 + details.

---

## Tests

### Unit Tests

- **`internal/admin/handler_test.go`**: Test each HTTP handler in isolation with a mock store and mock Kafka admin client.
  - Create topic: valid input, duplicate name (409), validation errors (400).
  - List topics: empty list, populated list.
  - Get topic: found, not found (404).
  - Delete topic: success, not found (404), has subscriptions (409).
  - Create subscription: valid input, bad topic_id (404), duplicate name (409), validation errors.
  - List subscriptions: all, filtered by topic_id.
  - Get subscription: found, not found.
  - Update subscription: mutable fields, immutable field rejection, not found.
  - Delete subscription: success, not found.

- **`internal/admin/store_test.go`**: Test SQLite repository with an in-memory SQLite database.
  - CRUD operations for topics and subscriptions.
  - Config version incrementing.
  - Unique constraint enforcement.
  - Foreign key enforcement (subscription -> topic).

- **`internal/admin/kafka_admin_test.go`**: Test Kafka admin wrapper with a mock Kafka client.
  - Create topic success/failure.
  - Delete topic success/failure.

- **`internal/admin/validation_test.go`**: Test validation functions directly.
  - Topic name regex: valid/invalid examples.
  - Subscription field ranges.
  - Target endpoint URI parsing.

### Integration Tests (docker-compose required)

- Create topic via API, verify Kafka topic exists (`pubsub.<name>`).
- Create subscription, verify it appears in list.
- Update subscription (enable/disable), verify config version increments.
- Delete subscription, then delete topic, verify both removed.
- Concurrent reads while writing (verify WAL mode handles it).

### Commands
```bash
# All unit tests
go test ./internal/admin/... -v -count=1

# With race detector
go test ./internal/admin/... -race -v -count=1

# Specific test
go test ./internal/admin/... -run TestCreateTopic -v

# Integration tests (requires docker-compose up)
go test ./internal/admin/... -tags=integration -v -count=1
```

---

## Benchmarks + "Success"

**N/A for Admin API.** The admin API is not on the critical data path (ingest and delivery are). Admin operations are low-frequency (tens per day, not thousands per second). Correctness and clear error handling matter far more than throughput.

If needed later, a simple benchmark for SQLite read throughput can be added:
```bash
go test ./internal/admin/... -bench BenchmarkStoreListSubscriptions -benchmem
```

---

# Please produce (no code yet):

## 1) Recommended API Surface

9 endpoints total on the admin service:

| # | Method | Path | Behavior |
|---|--------|------|----------|
| 1 | POST | `/v1/admin/topics` | Create topic + Kafka topic |
| 2 | GET | `/v1/admin/topics` | List all topics |
| 3 | GET | `/v1/admin/topics/{id}` | Get single topic |
| 4 | DELETE | `/v1/admin/topics/{id}` | Delete topic (blocked if subs exist) |
| 5 | POST | `/v1/admin/subscriptions` | Create subscription |
| 6 | GET | `/v1/admin/subscriptions` | List subscriptions (optional `?topic_id=` filter) |
| 7 | GET | `/v1/admin/subscriptions/{id}` | Get single subscription |
| 8 | PATCH | `/v1/admin/subscriptions/{id}` | Partial update (enable/disable, change filter/target/retry) |
| 9 | DELETE | `/v1/admin/subscriptions/{id}` | Delete subscription |

Plus supporting endpoints:
- `GET /v1/admin/config/version` -- config version for polling
- `GET /healthz` -- health check
- `GET /metrics` -- Prometheus metrics

## 2) Folder Structure

```
pubsub-router/
|-- cmd/
|   |-- admin/
|   |   |-- main.go              # Admin service entrypoint
|-- internal/
|   |-- admin/
|   |   |-- handler.go           # HTTP handlers (routes + request/response logic)
|   |   |-- handler_test.go      # Handler unit tests (mock store + kafka)
|   |   |-- store.go             # SQLite repository (CRUD + config version)
|   |   |-- store_test.go        # Store tests (in-memory SQLite)
|   |   |-- kafka_admin.go       # Kafka topic create/delete wrapper
|   |   |-- kafka_admin_test.go  # Kafka admin mock tests
|   |   |-- validation.go        # Input validation functions
|   |   |-- validation_test.go   # Validation unit tests
|   |-- core/
|   |   |-- topic.go             # Topic struct (shared with other services)
|   |   |-- subscription.go      # Subscription struct (shared)
|   |-- config/
|   |   |-- config.go            # Shared config loading (env vars)
|   |-- metrics/
|   |   |-- metrics.go           # Prometheus metric definitions
```

The admin service code lives entirely in `cmd/admin/` (entrypoint) and `internal/admin/` (logic). Shared model types live in `internal/core/`. This matches the folder structure defined in ARCH.md.

## 3) Step-by-step Task Plan

See "Tighten the plan into 5-12 small tasks" below.

## 4) Benchmark Plan

N/A for Admin API. See Benchmarks section above for rationale.

---

# Tighten the plan into 5-12 small tasks (STRICT)

### Task 1: SQLite Store + Schema Migration
- **Outcome:** SQLite repository with auto-migration (creates `topics`, `subscriptions`, `config_meta` tables), CRUD methods for topics and subscriptions, config version incrementing, WAL mode enabled.
- **Files to create/modify:** `internal/admin/store.go`, `internal/admin/store_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestStore -v -count=1
  go test ./internal/admin/... -run TestStore -race -count=1
  ```
- **Commit message:** `feat(admin): SQLite store with topic/subscription CRUD and config versioning`

### Task 2: Validation Functions
- **Outcome:** Standalone validation functions for topic creation, subscription creation, and subscription update. Field-level error details returned.
- **Files to create/modify:** `internal/admin/validation.go`, `internal/admin/validation_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestValidat -v -count=1
  ```
- **Commit message:** `feat(admin): input validation for topics and subscriptions`

### Task 3: Kafka Admin Client Wrapper
- **Outcome:** Thin wrapper around `franz-go` admin client for creating and deleting Kafka topics with the `pubsub.<name>` prefix. Handles broker errors gracefully.
- **Files to create/modify:** `internal/admin/kafka_admin.go`, `internal/admin/kafka_admin_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestKafkaAdmin -v -count=1
  ```
- **Commit message:** `feat(admin): Kafka admin client wrapper for topic management`

### Task 4: HTTP Handlers + Routing
- **Outcome:** All 9 CRUD endpoints wired up with `net/http` ServeMux, JSON request parsing, store calls, Kafka admin calls, error response formatting. Health and metrics endpoints. Config version endpoint.
- **Files to create/modify:** `internal/admin/handler.go`, `internal/admin/handler_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestHandler -v -count=1
  go test ./internal/admin/... -race -count=1
  ```
- **Commit message:** `feat(admin): HTTP handlers for topic/subscription CRUD API`

### Task 5: Admin Service Entrypoint + Metrics
- **Outcome:** `cmd/admin/main.go` wires up config, store, Kafka admin, handlers, Prometheus metrics, and starts HTTP server. Graceful shutdown on SIGINT/SIGTERM.
- **Files to create/modify:** `cmd/admin/main.go`, `internal/metrics/metrics.go` (admin-specific metrics)
- **Verification:**
  ```bash
  go build ./cmd/admin/...
  # Manual: run binary, curl /healthz, curl /metrics
  ```
- **Commit message:** `feat(admin): service entrypoint with graceful shutdown and metrics`

### Task 6: Integration Tests (with docker-compose Kafka)
- **Outcome:** Integration tests that start the admin service against a real Kafka broker (via docker-compose). Verify topic creation creates Kafka topic, subscription lifecycle, config version propagation.
- **Files to create/modify:** `internal/admin/integration_test.go` (build tag: `integration`)
- **Verification:**
  ```bash
  docker-compose -f deployments/docker-compose.yml up -d kafka
  go test ./internal/admin/... -tags=integration -v -count=1
  ```
- **Commit message:** `test(admin): integration tests for admin API with Kafka`

---

### Top 3 Risks/Unknowns

**Risk 1: SQLite concurrent access from multiple services (admin + ingest + delivery) reading the same database file.**
- Validation: Write a quick Go test with 3 goroutines doing concurrent reads + 1 writer against WAL-mode SQLite. Measure throughput and verify no `SQLITE_BUSY` errors under expected load.
- Time: ~10 minutes.

**Risk 2: Kafka admin topic creation latency and error handling -- broker might be slow or unavailable at startup.**
- Validation: Test `franz-go` admin client against a local Kafka (docker). Measure topic creation time (should be < 1s). Verify error returned when broker is down. Decide: should topic creation be synchronous (block the HTTP response) or async?
- Decision: synchronous for MVP (simpler; admin operations are infrequent). Return 503 if broker is down.
- Time: ~10 minutes.

**Risk 3: `net/http` ServeMux path parameter extraction for `{id}` segments.**
- Validation: Go 1.22+ `ServeMux` supports `{name}` path parameters natively. Verify by writing a small test with `http.NewServeMux` and a route like `GET /v1/admin/topics/{id}`. Confirm `r.PathValue("id")` works.
- Time: ~5 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Backend Admin API

### Coding Style
- Admin HTTP handlers go in `internal/admin/handler.go`. One function per endpoint, named `handleCreateTopic`, `handleListTopics`, etc.
- Store methods go in `internal/admin/store.go`. Interface-based (`AdminStore` interface) for testability.
- All SQL queries use parameterized statements (no string interpolation).
- Error responses use the standard `{error, message, details}` JSON format defined in ADMIN_API.md.
- Use `encoding/json` for request/response marshaling. No third-party JSON libraries.

### Dev Commands
```bash
go test ./internal/admin/... -v -count=1          # admin unit tests
go test ./internal/admin/... -race -count=1        # with race detector
go test ./internal/admin/... -tags=integration -v   # integration (needs Kafka)
go build ./cmd/admin/...                            # build admin binary
```

### Before You Commit Checklist
- [ ] `go test ./internal/admin/... -race` passes
- [ ] `go vet ./internal/admin/...` passes
- [ ] All new endpoints have corresponding handler tests
- [ ] Store tests cover the happy path + error cases
- [ ] Config version is incremented on every mutation
- [ ] API changes reflected in ADMIN_API.md

### Guardrails
- No breaking API changes to the admin endpoints without updating this doc and tests.
- Never bypass validation -- all input goes through `validation.go` before reaching the store.
- SQLite schema changes must be backward-compatible (additive only) or include a migration.
- Kafka topic names must always use the `pubsub.` prefix; never create raw topic names.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Backend Admin API

### Flow / Architecture
- Admin service is the single source of truth for topic/subscription config, backed by SQLite.
- Creating a topic writes to SQLite AND creates the Kafka topic (`pubsub.<name>`) synchronously.
- Other services (ingest, delivery) poll `GET /v1/admin/config/version` every 5 seconds and reload config when the version changes.

### Key Engineering Decisions + Tradeoffs
- SQLite with WAL mode for persistence: zero-dependency, concurrent reads, sufficient for MVP. Trade-off: single-writer bottleneck (acceptable for low-frequency admin ops).
- Synchronous Kafka topic creation: simpler than async; admin ops are infrequent. Trade-off: API latency depends on broker responsiveness.
- Global config version counter: simple polling-friendly mechanism for change detection. Trade-off: any mutation triggers a full reload by consumers (acceptable at MVP scale).
- `net/http` stdlib router (Go 1.22+): no framework dependency, built-in path parameters. Trade-off: less ergonomic than chi/gorilla but fewer dependencies.

### Limits of MVP + Next Steps
- No authentication/authorization on admin endpoints (add in v2).
- No pagination on list endpoints (add `?limit=&offset=` if topic/subscription counts grow).
- No audit log of admin changes (add event sourcing or changelog table).
- No webhook/push notification for config changes (polling only; add SSE or WebSocket for lower latency).

### How to Run Locally + How to Validate
- Start Kafka: `docker-compose up kafka`.
- Run admin service: `go run ./cmd/admin/...` (listens on :8080).
- Create a topic: `curl -X POST http://localhost:8080/v1/admin/topics -d '{"name":"test-topic"}'`.
- List topics: `curl http://localhost:8080/v1/admin/topics`.
- Check config version: `curl http://localhost:8080/v1/admin/config/version`.

---

## READY FOR APPROVAL

# /docs/arch/ARCH.md -- Architecture & System Design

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
- **Role:** Architect / System Designer
- **Scope:** Overall system architecture, component boundaries, data model, API contracts, delivery semantics, folder structure, and task breakdown. I do NOT own implementation code, CI/CD pipeline details, or frontend component design.
- **File you will write:** `/docs/arch/ARCH.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** Admin UI + Admin HTTP API to create, list, update, and delete Topics.
- **FR2:** Admin UI + Admin HTTP API to create, list, update (including enable/disable), and delete Subscriptions. A subscription binds a topic to a target gRPC endpoint with optional attribute filters, retry policy, and DLQ policy.
- **FR3:** Ingest API accepts a generic event envelope (JSON over HTTP) and routes it to the appropriate Kafka topic.
- **FR4:** Delivery workers consume events from Kafka and push them to subscription targets via gRPC, respecting retry and DLQ policies.
- **FR5:** Disabled subscriptions receive zero deliveries.
- **FR6:** Observability: all services expose `/metrics` (Prometheus); Grafana dashboards for ingest rate, delivery latency, retry counts, DLQ depth, consumer lag.
- **Tests required:** unit tests for all business logic; integration tests covering publish -> Kafka -> deliver -> observe end-to-end.
- **Metrics required:** Prometheus counters/histograms + Grafana dashboards.

## Non-Functional Requirements
- Language/runtime: **Go 1.22+** for all backend services.
- Local dev: `docker-compose up` brings up Kafka (KRaft mode, no ZooKeeper), all Go services, Prometheus, Grafana, and a sample gRPC echo target.
- Observability: `/metrics` on every service + pre-provisioned Grafana dashboards.
- Safety: explicit failure behavior -- retries with exponential backoff + jitter; DLQ after max attempts; circuit breaker optional for v2.
- Documentation: README + CLAUDE.md + EXPLAIN.md contributions.
- Performance: benchmarks for the ingest critical path (target: >= 10k events/s locally, p95 publish latency < 20ms).

---

## Assumptions / System Model
- **Deployment environment:** local docker-compose for MVP; Kubernetes optional for later.
- **Failure modes:** process crash (Kafka consumer group rebalance handles it), Kafka unavailable (ingest returns 503, delivery pauses), network timeout to gRPC target (retry with backoff), bad/invalid input (reject at ingest with 400).
- **Delivery guarantees:** **at-least-once**. Duplicates are possible; consumers must be idempotent. Ordering is preserved **per partition key** (default: event `subject` field).
- **Multi-tenancy:** none for MVP. A `tenant` field can be added to the envelope later.

---

## Big Decisions

### Decision 1: Push Delivery vs. Clients Consuming Kafka Directly

| Option | Pros | Cons |
|--------|------|------|
| **Push delivery (recommended)** | Subscribers need only a gRPC server; routing, filtering, retries, DLQ all centralized; subscribers don't need Kafka client libs | Extra hop; system must manage delivery state |
| Pull (clients on Kafka) | Lower latency; simpler system | Every subscriber needs Kafka access + client config; filtering/retries are subscriber's problem; no centralized DLQ |

**Recommendation for MVP: Push delivery.** It keeps subscribers simple (just implement a gRPC method) and centralizes operational concerns. Pull can be added as a v2 optimization for high-throughput subscribers.

### Decision 2: Ingest via HTTP Only vs. Also gRPC Streaming

| Option | Pros | Cons |
|--------|------|------|
| **HTTP-only ingest (recommended)** | Simple; easy to test with curl/Postman; universal client support | Slightly higher per-message overhead than streaming |
| HTTP + gRPC streaming | Better throughput for bulk publishers | Added complexity; two code paths to test; premature for MVP |

**Recommendation for MVP: HTTP-only ingest** (`POST /v1/events`). gRPC streaming ingest can be added in v2 once we have real throughput numbers.

### Decision 3: Subscription-to-Kafka Mapping

**Topic naming:** Admin-created topics map 1:1 to Kafka topics with a prefix: `pubsub.<topic_name>`. Example: admin topic `orders` -> Kafka topic `pubsub.orders`.

**Partition key:** The event envelope's `subject` field is used as the Kafka partition key. This guarantees ordering for all events with the same subject (e.g., all events for order `ord-123` land on the same partition in order).

**Consumer group strategy:** Each subscription gets its own Kafka consumer group: `sub-<subscription_id>`. This ensures:
- Independent offset tracking per subscription.
- One subscription being slow/down does not block others on the same topic.
- Scaling a subscription's parallelism = adding consumers to its group (future).

**DLQ topic naming:** `pubsub.<topic_name>.dlq.<subscription_id>`.

---

## Data Model

### Topic
| Field | Type | Notes |
|-------|------|-------|
| id | string (UUID) | primary key |
| name | string | unique, lowercase alphanumeric + hyphens, 3-128 chars |
| partitions | int | default 6; set at creation, immutable |
| retention_hours | int | default 168 (7 days) |
| created_at | timestamp | |

### Subscription
| Field | Type | Notes |
|-------|------|-------|
| id | string (UUID) | primary key |
| name | string | unique, descriptive label |
| topic_id | string (UUID) | FK to Topic |
| filter | map[string]string | optional; match against event `attributes`; all keys must match (AND logic) |
| target_endpoint | string | gRPC address, e.g. `grpc://order-service:50051` |
| target_method | string | fully-qualified gRPC method, e.g. `target.v1.EventReceiver/ReceiveEvent` |
| retry_max_attempts | int | default 5 |
| retry_initial_backoff_ms | int | default 500 |
| retry_max_backoff_ms | int | default 30000 |
| retry_backoff_multiplier | float | default 2.0 |
| dlq_enabled | bool | default true |
| enabled | bool | default true |
| created_at | timestamp | |
| updated_at | timestamp | |

### Event Envelope
| Field | Type | Notes |
|-------|------|-------|
| id | string (UUID) | assigned by ingest if not provided |
| type | string | required, e.g. `order.created` |
| source | string | required, e.g. `orders-service` |
| subject | string | optional; used as Kafka partition key |
| time | timestamp | assigned by ingest if not provided |
| attributes | map[string]string | optional; used for subscription filtering |
| payload | bytes | opaque; ingest does not parse |
| content_type | string | e.g. `application/json`, `application/protobuf` |

### Validation Rules
- Topic name: `^[a-z][a-z0-9-]{2,127}$`
- Subscription name: `^[a-z][a-z0-9-]{2,127}$`
- Target endpoint: must parse as valid URI with scheme `grpc://` or `grpcs://`.
- Event envelope: `type` and `source` are required; `id` and `time` are auto-filled if absent.
- Payload max size: 1 MB.

### Versioning Strategy
- Subscription config changes take effect on the next poll cycle (delivery workers poll config every 5 seconds).
- No versioning of events; envelope schema is fixed for MVP.

### Persistence (MVP)
- **SQLite** for topic and subscription metadata (simple, zero-dependency, sufficient for local dev).
- Kafka handles event storage and delivery state (offsets).
- DLQ messages stored in dedicated Kafka topics.

---

## APIs

### Admin API

Base path: `/v1/admin`

**Topics:**

| Method | Path | Body | Response | Notes |
|--------|------|------|----------|-------|
| POST | `/v1/admin/topics` | `{ name, partitions?, retention_hours? }` | `201 { topic }` | Creates Kafka topic |
| GET | `/v1/admin/topics` | - | `200 { topics: [...] }` | List all |
| GET | `/v1/admin/topics/{id}` | - | `200 { topic }` | |
| DELETE | `/v1/admin/topics/{id}` | - | `204` | Fails if subscriptions exist |

**Subscriptions:**

| Method | Path | Body | Response | Notes |
|--------|------|------|----------|-------|
| POST | `/v1/admin/subscriptions` | `{ name, topic_id, filter?, target_endpoint, target_method, retry_*, dlq_enabled?, enabled? }` | `201 { subscription }` | |
| GET | `/v1/admin/subscriptions` | `?topic_id=` | `200 { subscriptions: [...] }` | Filter by topic optional |
| GET | `/v1/admin/subscriptions/{id}` | - | `200 { subscription }` | |
| PATCH | `/v1/admin/subscriptions/{id}` | partial update fields | `200 { subscription }` | Enable/disable, change filter, etc. |
| DELETE | `/v1/admin/subscriptions/{id}` | - | `204` | Stops delivery, removes consumer group |

**Error semantics:**
- `400` for validation failures (JSON body with `{ error, details }`)
- `404` for not found
- `409` for conflicts (duplicate name, topic has subscriptions on delete)
- `500` for internal errors

### Ingest API

| Method | Path | Body | Response | Notes |
|--------|------|------|----------|-------|
| POST | `/v1/events` | Event envelope JSON | `200 { id, topic, partition, offset }` | Synchronous Kafka produce |

The `topic` is determined by a required query parameter or a header: `POST /v1/events?topic=orders` or `X-PubSub-Topic: orders`.

**Error semantics:**
- `400` for invalid envelope or missing topic
- `404` if topic does not exist
- `503` if Kafka is unavailable (with `Retry-After` header)

### Delivery Target Contract (gRPC)

Subscribers must implement:

```protobuf
service EventReceiver {
  rpc ReceiveEvent(EventRequest) returns (EventResponse);
}

message EventRequest {
  string id = 1;
  string type = 2;
  string source = 3;
  string subject = 4;
  string time = 5;
  map<string, string> attributes = 6;
  bytes payload = 7;
  string content_type = 8;
  string subscription_id = 9;
  int32 attempt = 10;
}

message EventResponse {
  bool ack = 1;         // true = success, false = nack (retry)
  string message = 2;   // optional reason
}
```

**Ack/Nack semantics:**
- `ack=true`: delivery succeeded; offset committed.
- `ack=false`: explicit nack; retry immediately (counts as an attempt).
- gRPC error / timeout (5s default): retry with backoff.
- After `retry_max_attempts` exhausted: send to DLQ topic (if `dlq_enabled`), commit offset.

---

## Architecture / Component Boundaries

```
                    +-------------------+
                    |    Admin UI       |
                    |  (static SPA)     |
                    +--------+----------+
                             |
                             | HTTP
                             v
+------------+      +--------+----------+      +------------------+
|  Publisher  | ---> |   Admin Service   | ---> |     SQLite       |
|  (HTTP)     |      |  :8080            |      |  (topics/subs)   |
+------+------+      +-------------------+      +------------------+
       |
       | POST /v1/events
       v
+------+------+
| Ingest Svc  |      (reads topic config from SQLite or cache)
|  :8081      |
+------+------+
       |
       | Kafka produce
       v
+------+------+
|    Kafka    |      pubsub.<topic>  /  pubsub.<topic>.dlq.<sub_id>
|  :9092      |
+------+------+
       |
       | Kafka consume (one consumer group per subscription)
       v
+------+---------+
| Delivery Svc   |   (reads subscription config; pushes to targets)
|  :8082         |
+------+---------+
       |
       | gRPC push
       v
+------+---------+
| gRPC Targets   |   (subscriber services)
| e.g. echo:50051|
+-----------------+

Observability:
  All services --> Prometheus :9090 --> Grafana :3000
```

### Component Responsibilities

**Admin Service (:8080)**
- Serves Admin UI (embedded static files).
- CRUD API for topics and subscriptions.
- Creates/deletes Kafka topics via Kafka admin client.
- Persists metadata to SQLite.
- Exposes `/metrics`.

**Ingest Service (:8081)**
- Validates event envelope.
- Resolves topic name to Kafka topic (`pubsub.<name>`).
- Produces message to Kafka (synchronous ack from broker).
- Caches topic list from SQLite (refreshed every 5s or via notification).
- Exposes `/metrics` (ingest rate, latency histogram, error count by type).

**Delivery Service (:8082)**
- On startup and every 5s: polls SQLite for active subscriptions.
- For each enabled subscription: runs a consumer goroutine in consumer group `sub-<id>`.
- On message: check filter match -> call gRPC target -> handle ack/nack/error -> retry or DLQ.
- Manages retry backoff (exponential + jitter, capped).
- Produces to DLQ topic on exhausted retries.
- Exposes `/metrics` (delivery rate, latency histogram, retry count, DLQ count, consumer lag).

**Config Change Propagation:**
- Polling-based (5-second interval). Services query SQLite for current topic/subscription state.
- Delivery service detects new/removed/changed subscriptions and adjusts consumer goroutines accordingly.
- No event bus needed for MVP; polling is simple and sufficient.

**Concurrency Model:**
- Delivery service: one goroutine per subscription, each running a Kafka consumer loop.
- Worker pool per subscription (configurable, default 1) for parallel delivery within a partition (future).
- Rate limiting: not in MVP; can be added per-subscription later.

**Backpressure:**
- Kafka consumer `fetch.max.bytes` and `max.poll.records` limit batch size.
- If a gRPC target is slow, that subscription's consumer naturally slows (blocking on delivery).
- Other subscriptions are unaffected (independent consumer groups).

---

## Correctness Invariants

1. **Disabled subscription receives zero deliveries.** When `enabled=false`, the delivery service must stop the consumer goroutine for that subscription and not process any messages. Test: disable a subscription, publish events, verify zero delivery attempts.

2. **At-least-once delivery.** Kafka offsets are committed only after successful delivery (ack) or DLQ routing. A crash mid-delivery results in re-delivery on restart. Test: kill delivery service mid-flight, restart, verify message is redelivered.

3. **Retry attempts never exceed `max_attempts`.** After `max_attempts` failed deliveries, the message is sent to DLQ (if enabled) or dropped (if DLQ disabled), and the offset is committed. Test: configure a subscription with `max_attempts=3`, target always nacks, verify exactly 3 attempts then DLQ.

4. **Filter correctness.** A subscription with filter `{env: "prod", region: "us"}` receives only events whose `attributes` contain both `env=prod` AND `region=us`. Test: publish events with various attribute combinations, verify only matching events are delivered.

5. **Ordering within partition key.** Events with the same `subject` are delivered in order to a given subscription (since they land on the same Kafka partition and the consumer processes sequentially). Test: publish ordered events with same subject, verify delivery order.

6. **Invalid events are rejected at ingest.** Missing required fields (`type`, `source`) return 400. Oversized payloads (>1MB) return 413. Test: send invalid payloads, verify rejection + metrics increment.

7. **Topic deletion blocked if subscriptions exist.** Prevents orphaned subscriptions. Test: create topic + subscription, attempt delete topic, verify 409.

8. **Admin operations are idempotent where appropriate.** Creating a topic with the same name returns 409 (not a duplicate). Enabling an already-enabled subscription is a no-op 200.

---

## Tests

### Unit Tests
- `admin/handler`: validation logic, CRUD operations, error mapping.
- `ingest/handler`: envelope validation, topic resolution, Kafka produce mock.
- `delivery/worker`: filter matching, retry logic (backoff calculation), DLQ routing decision.
- `delivery/consumer`: consumer lifecycle (start/stop on config change).
- `shared/model`: data model validation functions.

### Integration Tests (docker-compose)
- **End-to-end publish-deliver:** create topic + subscription, publish event, verify gRPC target receives it.
- **Filter test:** create subscription with filter, publish matching and non-matching events, verify only matching delivered.
- **Retry + DLQ:** configure target to fail N times, verify retry count, then DLQ arrival.
- **Disable subscription:** disable, publish, verify no delivery; re-enable, verify delivery resumes.
- **Topic lifecycle:** create topic, publish, delete subscription, delete topic.

### Failure Injection Tests
- **Kafka down:** stop Kafka container, attempt publish, verify 503; restart Kafka, verify recovery.
- **Target unavailable:** stop gRPC target, publish event, verify retries; restart target, verify eventual delivery.
- **Delivery service crash:** kill delivery mid-processing, restart, verify at-least-once (message redelivered).

### Commands
```bash
# Unit tests
go test ./... -v -count=1

# Integration tests (requires docker-compose up)
go test ./... -tags=integration -v -count=1

# Specific test
go test ./delivery/... -run TestFilterMatching -v

# Race detector
go test ./... -race -count=1
```

---

## Benchmarks + "Success"

**What to measure:**
- Ingest throughput: events/second through `POST /v1/events` to Kafka ack.
- Ingest latency: p50, p95, p99 of publish roundtrip.
- Delivery throughput: events/second from Kafka consume to gRPC target ack.
- Delivery latency: p50, p95, p99 of consume-to-deliver.

**Target success criteria:**
- Ingest: >= 10,000 events/s locally, p95 < 20ms.
- Delivery: >= 5,000 events/s per subscription, p95 < 50ms (depends on target latency).
- Memory: steady state < 256MB per service.

**Benchmark commands:**
```bash
# Ingest benchmark
go test ./ingest/... -bench BenchmarkPublish -benchmem -benchtime=10s

# Load test with hey or vegeta (integration)
hey -n 100000 -c 50 -m POST -H "Content-Type: application/json" \
  -D event.json http://localhost:8081/v1/events?topic=bench-topic
```

---

# Please produce (no code yet):

## 1) Recommended API Surface

See the **APIs** section above. Summary:
- **Admin API** (6 endpoints): CRUD for topics (4) and subscriptions (5 including list-by-topic).
- **Ingest API** (1 endpoint): `POST /v1/events?topic=<name>`.
- **Delivery Target Contract** (1 gRPC method): `EventReceiver/ReceiveEvent`.
- **Health/metrics** on all services: `GET /healthz`, `GET /metrics`.

## 2) Folder Structure

```
pubsub-router/
|-- cmd/
|   |-- admin/          # main.go for admin service
|   |-- ingest/         # main.go for ingest service
|   |-- delivery/       # main.go for delivery service
|-- internal/
|   |-- admin/
|   |   |-- handler.go      # HTTP handlers
|   |   |-- store.go         # SQLite repository
|   |   |-- kafka_admin.go   # Kafka topic management
|   |-- ingest/
|   |   |-- handler.go      # HTTP handler for /v1/events
|   |   |-- producer.go     # Kafka producer wrapper
|   |-- delivery/
|   |   |-- manager.go      # Subscription lifecycle manager
|   |   |-- worker.go       # Per-subscription consumer + delivery loop
|   |   |-- filter.go       # Attribute filter matching
|   |   |-- retry.go        # Retry/backoff logic
|   |   |-- dlq.go          # DLQ producer
|   |-- model/
|   |   |-- topic.go        # Topic struct + validation
|   |   |-- subscription.go # Subscription struct + validation
|   |   |-- event.go        # Event envelope struct + validation
|   |-- config/
|   |   |-- config.go       # Shared config (env vars, defaults)
|   |-- metrics/
|   |   |-- metrics.go      # Prometheus metric definitions
|-- proto/
|   |-- target/v1/
|   |   |-- target.proto    # EventReceiver service definition
|-- ui/
|   |-- (Admin SPA assets)  # Embedded in admin binary
|-- deployments/
|   |-- docker-compose.yml
|   |-- prometheus.yml
|   |-- grafana/
|   |   |-- dashboards/
|   |   |-- datasources/
|   |-- sample-target/      # Sample gRPC echo server (Go)
|-- go.mod
|-- go.sum
|-- Makefile
|-- README.md
|-- CLAUDE.md
|-- EXPLAIN.md
```

**Ownership:**
- `cmd/` + `internal/admin/`: Admin API team
- `internal/ingest/`: Ingest/Kafka team
- `internal/delivery/`: Delivery team
- `internal/model/`, `internal/config/`, `internal/metrics/`: Shared (architect sets interface, teams implement)
- `proto/`: Architect defines, delivery team generates
- `deployments/`: SRE/DevOps team
- `ui/`: Frontend team

## 3) Step-by-step Task Plan

See "Tighten the plan into 5-12 small tasks" below.

## 4) Benchmark Plan

See **Benchmarks + "Success"** section above. Success = ingest >= 10k events/s, p95 < 20ms; delivery >= 5k events/s per sub, p95 < 50ms.

---

# Tighten the plan into 5-12 small tasks (STRICT)

### Task 1: Project Scaffold + Shared Models + Config
- **Outcome:** Go module initialized, folder structure created, shared models (Topic, Subscription, Event) with validation, config loading from env vars, Prometheus metric stubs.
- **Files to create/modify:** `go.mod`, `go.sum`, `internal/model/*.go`, `internal/config/config.go`, `internal/metrics/metrics.go`, `Makefile`.
- **Verification:**
  ```bash
  go build ./...
  go test ./internal/model/... -v
  go vet ./...
  ```
- **Commit message:** `feat: scaffold project, shared models, config, and metrics`

### Task 2: Admin Service (API + SQLite + Kafka Topic Management)
- **Outcome:** Admin HTTP API fully functional: CRUD for topics and subscriptions, SQLite persistence, Kafka topic create/delete via admin client. Health + metrics endpoints.
- **Files to create/modify:** `cmd/admin/main.go`, `internal/admin/handler.go`, `internal/admin/store.go`, `internal/admin/kafka_admin.go`, `internal/admin/handler_test.go`, `internal/admin/store_test.go`.
- **Verification:**
  ```bash
  go test ./internal/admin/... -v
  # Integration: docker-compose up kafka; curl POST/GET topics and subscriptions
  ```
- **Commit message:** `feat: admin service with topic/subscription CRUD, SQLite, Kafka admin`

### Task 3: Ingest Service (HTTP -> Kafka Produce)
- **Outcome:** Ingest HTTP endpoint validates envelope, resolves topic, produces to Kafka synchronously, returns offset. Caches topic list. Health + metrics.
- **Files to create/modify:** `cmd/ingest/main.go`, `internal/ingest/handler.go`, `internal/ingest/producer.go`, `internal/ingest/handler_test.go`, `internal/ingest/producer_test.go`.
- **Verification:**
  ```bash
  go test ./internal/ingest/... -v
  # Integration: publish event via curl, consume from Kafka topic to verify
  ```
- **Commit message:** `feat: ingest service with HTTP publish and Kafka produce`

### Task 4: Delivery Service (Kafka Consume + gRPC Push + Retry + DLQ)
- **Outcome:** Delivery service polls for subscriptions, manages consumer goroutines, delivers via gRPC, handles retries with exponential backoff, routes to DLQ on exhaustion. Filter matching. Health + metrics.
- **Files to create/modify:** `cmd/delivery/main.go`, `internal/delivery/manager.go`, `internal/delivery/worker.go`, `internal/delivery/filter.go`, `internal/delivery/retry.go`, `internal/delivery/dlq.go`, `proto/target/v1/target.proto`, generated gRPC code, `internal/delivery/*_test.go`.
- **Verification:**
  ```bash
  go test ./internal/delivery/... -v
  # Integration: full publish -> deliver -> echo target
  ```
- **Commit message:** `feat: delivery service with gRPC push, retries, DLQ, filtering`

### Task 5: Docker-Compose + Observability (Prometheus + Grafana)
- **Outcome:** `docker-compose up` runs Kafka (KRaft), admin, ingest, delivery, Prometheus, Grafana, and sample gRPC echo target. Pre-provisioned Grafana dashboards for ingest rate, delivery latency, retries, DLQ, consumer lag.
- **Files to create/modify:** `deployments/docker-compose.yml`, `deployments/prometheus.yml`, `deployments/grafana/datasources/*.yml`, `deployments/grafana/dashboards/*.json`, `deployments/sample-target/main.go`, Dockerfiles for each service.
- **Verification:**
  ```bash
  docker-compose -f deployments/docker-compose.yml up -d
  curl http://localhost:8080/healthz   # admin
  curl http://localhost:8081/healthz   # ingest
  curl http://localhost:8082/healthz   # delivery
  curl http://localhost:9090/api/v1/targets  # prometheus
  curl http://localhost:3000/api/health      # grafana
  ```
- **Commit message:** `feat: docker-compose with Kafka, services, Prometheus, Grafana`

### Task 6: Integration Tests + Benchmarks
- **Outcome:** Full integration test suite (publish -> deliver -> verify, filter tests, retry/DLQ tests, disable/enable tests). Ingest benchmarks. Load test script.
- **Files to create/modify:** `tests/integration_test.go`, `tests/benchmark_test.go`, `tests/loadtest.sh`, `tests/event.json`.
- **Verification:**
  ```bash
  docker-compose -f deployments/docker-compose.yml up -d
  go test ./tests/... -tags=integration -v -count=1
  go test ./internal/ingest/... -bench BenchmarkPublish -benchmem
  ```
- **Commit message:** `test: integration tests and ingest benchmarks`

### Task 7: Admin UI (Static SPA)
- **Outcome:** Simple admin web UI (embedded in admin service binary) to manage topics and subscriptions. List/create/edit/delete topics. List/create/edit/enable/disable/delete subscriptions. Basic dashboard showing system health.
- **Files to create/modify:** `ui/index.html`, `ui/app.js`, `ui/style.css`, `internal/admin/ui_embed.go`.
- **Verification:**
  ```bash
  docker-compose up admin
  # Open http://localhost:8080/ in browser
  # Create topic, create subscription, verify via API
  ```
- **Commit message:** `feat: admin UI for topic and subscription management`

---

### Top 3 Risks/Unknowns

**Risk 1: Kafka consumer group rebalancing latency when subscriptions are added/removed frequently.**
- Validation: Spin up Kafka in docker, create 10 subscriptions rapidly, measure rebalance time. Should be < 5s per rebalance. If problematic, consider static partition assignment.
- Time: ~10 minutes.

**Risk 2: SQLite contention under concurrent reads from admin + ingest + delivery services.**
- Validation: Run a quick Go benchmark with 3 concurrent readers + 1 writer against SQLite with WAL mode. WAL mode should handle this fine for MVP throughput. If not, switch to PostgreSQL (add to docker-compose).
- Time: ~10 minutes.

**Risk 3: gRPC target connection management -- stale connections, DNS resolution for dynamic targets.**
- Validation: Write a small test that creates a gRPC client, connects to target, kills target, reconnects. Verify `grpc.WithDefaultServiceConfig` with retry policy handles reconnection. Use `dns:///` resolver.
- Time: ~15 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Architect

### Coding Style
- All Go code must pass `go vet`, `golangci-lint run`, and `go test -race`.
- Use `internal/` for all non-main packages; nothing should be importable from outside.
- Error handling: always wrap errors with `fmt.Errorf("context: %w", err)`.
- Logging: use `slog` (structured logging, stdlib). No `log.Println`.
- HTTP handlers: use `net/http` stdlib (no frameworks for MVP).
- Kafka: use `github.com/twmb/franz-go` (pure Go, well-maintained).
- gRPC: use `google.golang.org/grpc` + `protoc-gen-go-grpc`.
- SQLite: use `github.com/mattn/go-sqlite3` with WAL mode enabled.

### Dev Commands
```bash
make build          # build all binaries
make test           # go test ./... -race -count=1
make lint           # golangci-lint run
make proto          # regenerate protobuf/gRPC code
make docker-up      # docker-compose up -d
make docker-down    # docker-compose down -v
```

### Before You Commit Checklist
- [ ] `make test` passes
- [ ] `make lint` passes
- [ ] No new TODO without a linked issue
- [ ] API changes reflected in this doc and EXPLAIN.md
- [ ] Integration tests updated if behavior changed

### Guardrails
- No breaking API changes without updating docs/tests.
- No direct Kafka topic creation outside admin service.
- All Kafka topic names must use `pubsub.` prefix.
- Subscription consumer groups must use `sub-` prefix.
- Never commit SQLite database files.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Architect

### Flow / Architecture
- Event lifecycle: Publisher -> Ingest (HTTP) -> Kafka topic -> Delivery consumer -> gRPC target (or DLQ).
- Admin service manages config (topics/subscriptions) in SQLite; other services poll for changes.
- Each subscription = independent Kafka consumer group = independent delivery pipeline.

### Key Engineering Decisions + Tradeoffs
- Push delivery over pull: simpler for subscribers, centralizes retry/DLQ logic, adds one hop.
- HTTP-only ingest for MVP: simplicity over streaming throughput; gRPC streaming planned for v2.
- SQLite for metadata: zero-dependency, sufficient for local dev; swap to Postgres for production.
- Polling for config changes (5s): simple, no event bus needed; adds up to 5s delay for config updates.
- `subject` as partition key: preserves per-entity ordering; even distribution depends on subject cardinality.

### Limits of MVP + Next Steps
- No authentication/authorization (add in v2).
- No multi-tenancy (add tenant field to envelope + per-tenant topic namespacing).
- No pull-based consumption (add Kafka consumer endpoint for power users).
- No gRPC streaming ingest (add for high-throughput publishers).
- No circuit breaker on delivery (add per-subscription circuit breaker).
- No horizontal scaling (single instance per service; scale via Kubernetes replicas later).

### How to Run Locally + How to Validate
- `docker-compose up` brings up everything.
- Create a topic and subscription via Admin UI or curl.
- Publish an event via `curl POST /v1/events?topic=<name>`.
- Observe delivery in sample echo target logs.
- Check Grafana dashboards at `http://localhost:3000`.
- Run integration tests: `go test ./tests/... -tags=integration -v`.

---

## READY FOR APPROVAL

# /docs/backend/INGEST_DELIVERY.md -- Ingest + Kafka Routing + Push Delivery Backend Plan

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
- **Role:** Backend Ingest/Kafka + Delivery
- **Scope:** Ingest HTTP API for event publishing, envelope validation, Kafka produce with topic mapping and partition key strategy, backpressure handling. Delivery workers that consume from Kafka, discover subscriptions via admin API polling, push events to gRPC targets with retries/backoff, route exhausted messages to DLQ, and track delivery attempts. I do NOT own the Admin API/UI, SQLite persistence for admin state, docker-compose/infrastructure, or frontend.
- **File you will write:** `/docs/backend/INGEST_DELIVERY.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** Ingest HTTP endpoint (`POST /v1/events?topic=<name>`) validates the event envelope and produces it to the corresponding Kafka topic (`pubsub.<name>`) synchronously.
- **FR2:** Ingest rejects invalid envelopes (missing `type`/`source`, oversized payload >1 MB) with 400/413 and increments error metrics.
- **FR3:** Ingest returns 404 if the requested topic does not exist, and 503 with `Retry-After` if Kafka is unavailable.
- **FR4:** Delivery workers poll the admin API config version endpoint (`GET /v1/admin/config/version`) every 5 seconds to discover subscription changes; on version bump, reload full subscription list.
- **FR5:** For each enabled subscription, a dedicated Kafka consumer (consumer group `sub-<subscription_id>`) consumes events from the bound topic.
- **FR6:** Delivery pushes each event to the subscription's gRPC target via the `EventReceiver/ReceiveEvent` method, respecting the subscription's retry policy (exponential backoff + jitter, capped at `retry_max_backoff_ms`).
- **FR7:** After `retry_max_attempts` exhausted: if `dlq_enabled`, produce to DLQ topic (`pubsub.<topic_name>.dlq.<subscription_id>`) and commit offset; if DLQ disabled, drop and commit offset. Both paths increment metrics.
- **FR8:** Disabled subscriptions (`enabled=false`) have their consumer goroutines stopped; zero deliveries occur.
- **FR9:** Subscription attribute filters are evaluated before delivery: only events whose `attributes` contain all filter key-value pairs (AND logic) are delivered; non-matching events have their offsets committed silently.
- **FR10:** Both services expose `/healthz` and `/metrics` (Prometheus).
- **Tests required:** unit tests for envelope validation, topic resolution, filter matching, retry/backoff logic, DLQ routing; integration test for full publish-to-delivery flow.
- **Metrics required:** Prometheus counters/histograms for ingest rate, ingest latency, ingest errors (by type), delivery rate, delivery latency, retry count, DLQ count, consumer lag, filter skip count.

## Non-Functional Requirements
- Language/runtime: **Go 1.22+**.
- Local dev: docker-compose brings up everything (ingest and delivery depend on Kafka and admin service being available).
- Observability: `/metrics` + `/healthz` on both ingest (:8081) and delivery (:8082) services.
- Safety: at-least-once delivery; retries with exponential backoff + jitter; DLQ for poison messages; backpressure via Kafka consumer flow control.
- Documentation: README + CLAUDE.md + EXPLAIN.md contributions.
- Performance: ingest throughput >= 10,000 events/s locally (p95 < 20ms); delivery throughput >= 5,000 events/s per subscription (p95 < 50ms excluding target latency).

---

## Assumptions / System Model
- **Deployment environment:** local docker-compose for MVP; Kubernetes optional for later.
- **Failure modes:** Kafka unavailable (ingest returns 503, delivery pauses and retries connection), gRPC target down/slow (retry with backoff, then DLQ), process crash (Kafka consumer group rebalance, at-least-once redelivery), bad input (reject at ingest with 400).
- **Delivery guarantees:** **at-least-once**. Duplicates are possible; consumers must be idempotent. Ordering is preserved **per partition key** (the event `subject` field).
- **Multi-tenancy:** none for MVP.
- **Frozen decisions from ARCH.md:** HTTP-only ingest for MVP (gRPC streaming deferred to v2), `pubsub.<name>` Kafka topic prefix, `sub-<id>` consumer group prefix, `subject` as partition key, push delivery model, polling-based config propagation (5s), `franz-go` for Kafka, `net/http` stdlib for HTTP, exponential backoff + jitter for retries, DLQ topic naming `pubsub.<topic_name>.dlq.<subscription_id>`.

---

## Data Model (as relevant to your role)

### Event Envelope (Ingest input)
| Field | Type | Required | Notes |
|-------|------|----------|-------|
| id | string (UUID) | no | auto-assigned by ingest if absent |
| type | string | **yes** | e.g. `order.created`; max 256 chars |
| source | string | **yes** | e.g. `orders-service`; max 256 chars |
| subject | string | no | used as Kafka partition key; max 256 chars |
| time | timestamp (RFC3339) | no | auto-assigned by ingest if absent |
| attributes | map[string]string | no | used for subscription filtering; max 10 entries, key/value max 64 chars each |
| payload | bytes (base64 in JSON) | no | opaque; max 1 MB |
| content_type | string | no | e.g. `application/json`; max 128 chars |

### Validation Rules (Ingest)
- `type` required, non-empty, max 256 chars.
- `source` required, non-empty, max 256 chars.
- `id` if provided must be valid UUID; otherwise auto-generated (UUIDv4).
- `time` if provided must be valid RFC3339; otherwise set to `time.Now().UTC()`.
- `subject` if provided, max 256 chars. If absent, partition key is empty (Kafka round-robin).
- `payload` max 1 MB (1,048,576 bytes after base64 decode).
- `attributes` max 10 entries; keys and values non-empty, max 64 chars each.
- `content_type` max 128 chars.
- Total request body max 2 MB (safety cap).

### Kafka Message Mapping
| Kafka Field | Source |
|-------------|--------|
| Topic | `pubsub.<topic_name>` (from query param / header) |
| Key | `event.subject` (UTF-8 bytes); nil if subject absent |
| Value | full event envelope serialized as JSON |
| Headers | `event-id`: envelope id, `event-type`: envelope type, `event-source`: envelope source |
| Partition | determined by Kafka partitioner from key (murmur2 hash of subject) |

### Subscription (consumed from Admin API -- read-only)
The delivery service reads subscriptions from `GET /v1/admin/subscriptions`. Schema as defined in ADMIN_API.md. Key fields used by delivery:
- `id`, `topic_id`, `filter`, `target_endpoint`, `target_method`, `retry_max_attempts`, `retry_initial_backoff_ms`, `retry_max_backoff_ms`, `retry_backoff_multiplier`, `dlq_enabled`, `enabled`.

### Topic (consumed from Admin API -- read-only)
The ingest service reads topics from `GET /v1/admin/topics` to build a name-to-topic lookup cache. Key fields: `id`, `name`.

### Delivery Attempt Tracking (MVP)
**Approach: in-memory retry with bounded attempts per message.**

Justification: For MVP, each delivery worker processes messages sequentially within a partition. When a delivery fails, the worker retries inline (blocking on that message) with exponential backoff up to `retry_max_attempts`. No external state store is needed because:
- Retry state is scoped to a single message's processing lifetime.
- If the delivery service crashes mid-retry, the Kafka offset has not been committed, so the message is redelivered from scratch on restart (at-least-once).
- This avoids the complexity of a retry topic or external store.

Trade-off: a slow/failing target blocks consumption for that subscription's partition. This is acceptable for MVP because each subscription has its own consumer group, so one slow subscription does not block others.

### Versioning Strategy
- Ingest and delivery poll `GET /v1/admin/config/version` every 5 seconds.
- On version change, full reload of topics (ingest) or subscriptions (delivery).
- No versioning of event envelope schema for MVP.

---

## APIs (as relevant to your role)

### Ingest API

**POST /v1/events?topic={topic_name}** -- Publish an event

The topic is specified via query parameter `topic` OR request header `X-PubSub-Topic`. Query parameter takes precedence if both are provided.

Request:
```json
{
  "type": "order.created",
  "source": "orders-service",
  "subject": "ord-123",
  "attributes": {"env": "prod", "region": "us-east"},
  "payload": "eyJvcmRlcl9pZCI6ICJvcmQtMTIzIn0=",
  "content_type": "application/json"
}
```

Response `200 OK`:
```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "topic": "orders",
  "partition": 3,
  "offset": 42
}
```

Errors:
- `400 VALIDATION_ERROR` -- invalid envelope (missing `type`/`source`, bad field values, missing topic param).
- `404 NOT_FOUND` -- topic does not exist.
- `413 PAYLOAD_TOO_LARGE` -- payload exceeds 1 MB or body exceeds 2 MB.
- `503 SERVICE_UNAVAILABLE` -- Kafka broker unreachable. Response includes `Retry-After: 5` header.

Error response format (matches Admin API convention):
```json
{
  "error": "VALIDATION_ERROR",
  "message": "Event envelope validation failed",
  "details": {
    "type": "required field is missing"
  }
}
```

### Ingest Health/Metrics

- `GET /healthz` -- returns `{"status": "ok"}` (200) or `{"status": "degraded", "kafka": "unavailable"}` (503) if Kafka producer cannot connect.
- `GET /metrics` -- Prometheus metrics.

### Delivery Target Contract (gRPC -- defined in ARCH.md, reproduced for completeness)

Subscribers implement:
```protobuf
service EventReceiver {
  rpc ReceiveEvent(EventRequest) returns (EventResponse);
}
```

Fields in `EventRequest`: `id`, `type`, `source`, `subject`, `time`, `attributes`, `payload`, `content_type`, `subscription_id`, `attempt`.

Ack/Nack semantics:
- `ack=true`: delivery succeeded; offset committed.
- `ack=false`: explicit nack; counts as a failed attempt, retry with backoff.
- gRPC error (Unavailable, DeadlineExceeded, etc.) or timeout (5s default): counts as a failed attempt, retry with backoff.
- After `retry_max_attempts` exhausted: route to DLQ (if enabled) or drop; commit offset.

### Delivery Health/Metrics

- `GET /healthz` -- returns `{"status": "ok"}` (200) with count of active subscription consumers.
- `GET /metrics` -- Prometheus metrics.

---

## Architecture / Component Boundaries (as relevant)

### Components I Own

**Ingest Service (:8081)**
- HTTP server (`net/http` stdlib) with a single publish endpoint.
- Envelope validator: parses JSON, validates required fields and sizes, auto-fills `id` and `time`.
- Topic resolver: maintains an in-memory cache of topic names (refreshed every 5s from admin API via config version polling). Rejects requests for unknown topics.
- Kafka producer: synchronous produce via `franz-go`. Waits for broker ack before returning 200 to the client. Uses `RequiredAcks: AllISRs` for durability.
- Backpressure: if Kafka produce times out (10s) or returns an error, return 503 to the client. The ingest service does not buffer messages locally -- it is a thin gateway.
- Metrics: `ingest_events_total` (counter, labels: topic, status), `ingest_latency_seconds` (histogram, labels: topic), `ingest_errors_total` (counter, labels: topic, error_type), `ingest_payload_bytes` (histogram).

**Delivery Service (:8082)**
- Subscription manager: on startup and every 5s, polls `GET /v1/admin/config/version`. On version change, fetches `GET /v1/admin/subscriptions` and diffs against in-memory state.
  - New enabled subscription: start a consumer goroutine.
  - Removed subscription: stop consumer goroutine, leave consumer group.
  - Disabled subscription: stop consumer goroutine.
  - Re-enabled subscription: start consumer goroutine.
  - Config change (filter, target, retry policy): stop old goroutine, start new one with updated config.
- Consumer goroutine (per subscription): creates a `franz-go` consumer in group `sub-<subscription_id>`, consuming from topic `pubsub.<topic_name>`.
- Delivery pipeline (per message):
  1. Deserialize event envelope from Kafka message value.
  2. Evaluate subscription filter: if event `attributes` do not match filter (AND logic), skip (commit offset, increment `delivery_filtered_total`).
  3. Create gRPC `EventRequest`, set `subscription_id` and `attempt=1`.
  4. Call gRPC target with 5s timeout.
  5. On success (`ack=true`): commit offset, increment `delivery_success_total`.
  6. On failure (`ack=false`, gRPC error, timeout): increment attempt counter, compute backoff, sleep, retry from step 4.
  7. After `retry_max_attempts` exhausted: if `dlq_enabled`, produce to DLQ topic, commit offset, increment `delivery_dlq_total`; otherwise drop, commit offset, increment `delivery_dropped_total`.
- DLQ producer: produces the original Kafka message (value + headers) to `pubsub.<topic_name>.dlq.<subscription_id>`. Adds headers: `dlq-reason`, `dlq-attempts`, `dlq-timestamp`, `dlq-subscription-id`.
- gRPC client management: one `grpc.ClientConn` per unique `target_endpoint`, reused across subscriptions targeting the same endpoint. Connections created lazily, closed when no subscriptions reference the endpoint. Uses `grpc.WithTransportCredentials(insecure.NewCredentials())` for MVP (no TLS).
- Metrics: `delivery_success_total` (counter, labels: topic, subscription_id), `delivery_errors_total` (counter, labels: topic, subscription_id, error_type), `delivery_retries_total` (counter, labels: topic, subscription_id), `delivery_dlq_total` (counter, labels: topic, subscription_id), `delivery_dropped_total` (counter, labels: topic, subscription_id), `delivery_filtered_total` (counter, labels: topic, subscription_id), `delivery_latency_seconds` (histogram, labels: topic, subscription_id), `delivery_active_subscriptions` (gauge), `delivery_consumer_lag` (gauge, labels: topic, subscription_id).

### Config Change Propagation (consumer side)

Both ingest and delivery services implement a lightweight config poller:
1. Every 5 seconds, `GET /v1/admin/config/version` from admin service at `http://admin:8080`.
2. Compare returned `config_version` to locally cached version.
3. If changed: ingest fetches `GET /v1/admin/topics`; delivery fetches `GET /v1/admin/subscriptions`.
4. Diff against in-memory cache, apply changes.
5. If admin service is unreachable, log warning, keep using cached config, retry next cycle.

### Concurrency Model

- **Ingest:** stateless HTTP handler; Go's `net/http` spawns a goroutine per request. Kafka producer is thread-safe (`franz-go` client handles internal batching and connection pooling). No additional goroutine management needed.
- **Delivery:** one long-lived goroutine per enabled subscription. The subscription manager goroutine handles lifecycle (start/stop). No worker pool within a subscription for MVP (sequential processing per partition ensures ordering).

### Backpressure Strategy

- **Ingest (Kafka slow/down):** synchronous produce means the HTTP request blocks. If Kafka is slow, the client sees higher latency. If Kafka is unreachable, produce returns error within 10s timeout, ingest returns 503. No internal buffering -- the publisher is the backpressure mechanism.
- **Delivery (target slow/down):** the consumer goroutine blocks on gRPC delivery + retries. Kafka consumer stops fetching (no poll, no commit). Consumer lag grows. Other subscriptions are unaffected. When the target recovers, the consumer catches up.

---

## Correctness Invariants (must be explicit)

1. **At-least-once delivery.** Kafka offsets are committed only after successful delivery (ack), filter skip, or DLQ routing. A crash mid-delivery results in re-delivery on restart. Test: kill delivery service mid-flight, restart, verify message is redelivered.

2. **Disabled subscription receives zero deliveries.** When `enabled=false`, the delivery service stops the consumer goroutine for that subscription. No messages are fetched or delivered. Test: disable subscription, publish events, verify zero delivery attempts and zero consumer lag growth.

3. **Retry attempts never exceed `retry_max_attempts`.** After exhausting attempts, the message goes to DLQ (if enabled) or is dropped, and the offset is committed. Test: configure `retry_max_attempts=3`, target always nacks, verify exactly 3 attempts then DLQ.

4. **Filter correctness (AND logic).** A subscription with filter `{"env": "prod", "region": "us"}` receives only events whose `attributes` contain both `env=prod` AND `region=us`. Events with extra attributes beyond the filter are still delivered (filter is a subset match). Test: publish events with various attribute combinations, verify only matching events are delivered.

5. **Ordering within partition key.** Events with the same `subject` are delivered in order to a given subscription (same Kafka partition, sequential consumer processing). Test: publish ordered events with same subject, verify delivery order at the gRPC target.

6. **Invalid events rejected at ingest.** Missing `type`/`source` returns 400. Payload >1 MB returns 413. Unknown topic returns 404. Test: send invalid payloads, verify rejection + error metrics increment.

7. **DLQ messages preserve original event data.** The DLQ message contains the original event envelope unchanged, with additional headers for debugging (`dlq-reason`, `dlq-attempts`, `dlq-timestamp`, `dlq-subscription-id`). Test: force DLQ, consume DLQ topic, verify original payload intact.

8. **Idempotency guidance.** The system provides at-least-once semantics; duplicates are possible on crash recovery. The event `id` field is propagated through the entire pipeline (Kafka header + gRPC request). Consumers SHOULD use `event.id + subscription_id` as a deduplication key. The system does not enforce deduplication -- that is the consumer's responsibility. The `id` field is auto-generated at ingest if absent, ensuring every event has a stable identifier.

---

## Tests

### Unit Tests

- **`internal/ingest/handler_test.go`**: Test the HTTP handler.
  - Valid publish: correct JSON, returns 200 with partition/offset.
  - Missing `type` field: returns 400.
  - Missing `source` field: returns 400.
  - Missing topic query param: returns 400.
  - Unknown topic: returns 404.
  - Oversized payload: returns 413.
  - Kafka produce failure: returns 503.
  - Auto-fill `id` and `time` when absent.
  - Topic specified via `X-PubSub-Topic` header.

- **`internal/ingest/producer_test.go`**: Test Kafka producer wrapper with mock.
  - Successful produce returns partition + offset.
  - Produce timeout returns error.
  - Verify Kafka message key = `subject`, headers set correctly.

- **`internal/ingest/validation_test.go`**: Test envelope validation.
  - Required fields present/absent.
  - Field size limits.
  - UUID format for `id`.
  - RFC3339 format for `time`.
  - Attributes count and size limits.

- **`internal/delivery/filter_test.go`**: Test attribute filter matching.
  - Empty filter matches everything.
  - Single key filter: match and no-match.
  - Multi-key filter (AND): all match, partial match (reject), no match.
  - Event with extra attributes beyond filter: still matches.

- **`internal/delivery/retry_test.go`**: Test backoff calculation.
  - First attempt: `retry_initial_backoff_ms`.
  - Subsequent attempts: exponential with multiplier.
  - Capped at `retry_max_backoff_ms`.
  - Jitter: backoff is within expected range (0.5x to 1.5x of computed value).

- **`internal/delivery/worker_test.go`**: Test delivery worker logic with mock gRPC client and mock Kafka consumer.
  - Successful delivery: ack, offset committed.
  - Nack then ack: retry succeeds on second attempt.
  - All attempts exhausted, DLQ enabled: message produced to DLQ, offset committed.
  - All attempts exhausted, DLQ disabled: message dropped, offset committed.
  - Filter skip: non-matching event, offset committed, no gRPC call made.

- **`internal/delivery/manager_test.go`**: Test subscription lifecycle management.
  - New subscription detected: goroutine started.
  - Subscription disabled: goroutine stopped.
  - Subscription re-enabled: goroutine started.
  - Subscription deleted: goroutine stopped.
  - Config change (filter/target): goroutine restarted with new config.

### Integration Tests (docker-compose required)

**End-to-end publish-to-delivery test:**
1. Start all services via docker-compose (Kafka, admin, ingest, delivery, sample gRPC echo target).
2. Create a topic via admin API: `POST /v1/admin/topics {"name": "integration-test"}`.
3. Create a subscription: `POST /v1/admin/subscriptions {"name": "test-sub", "topic_id": "<id>", "target_endpoint": "grpc://echo-target:50051", "target_method": "target.v1.EventReceiver/ReceiveEvent"}`.
4. Publish an event: `POST /v1/events?topic=integration-test {"type": "test.event", "source": "integration-test", "subject": "test-1", "payload": "dGVzdA=="}`.
5. Wait up to 10s for delivery.
6. Verify: echo target received the event (check echo target's log or a verification endpoint).
7. Verify: Prometheus metrics show `ingest_events_total{topic="integration-test"} == 1` and `delivery_success_total{topic="integration-test", subscription_id="<id>"} == 1`.

**Retry + DLQ test:**
1. Create subscription with `retry_max_attempts=2`, targeting a mock gRPC server that always returns `ack=false`.
2. Publish event.
3. Verify: `delivery_retries_total == 2`, `delivery_dlq_total == 1`.
4. Consume from DLQ topic, verify original event payload present.

**Filter test:**
1. Create subscription with filter `{"env": "prod"}`.
2. Publish event with `attributes: {"env": "prod"}` -- delivered.
3. Publish event with `attributes: {"env": "staging"}` -- filtered (not delivered).
4. Verify metrics: `delivery_success_total == 1`, `delivery_filtered_total == 1`.

**Disable/enable test:**
1. Create enabled subscription, publish event, verify delivery.
2. Disable subscription via PATCH.
3. Publish event, wait 10s, verify no delivery.
4. Re-enable subscription, publish event, verify delivery resumes.

### Failure Injection Tests

- **Kafka down:** stop Kafka container, attempt publish via ingest, verify 503 response. Restart Kafka, verify ingest recovers. Verify delivery service resumes consuming after Kafka comes back.
- **Target unavailable:** stop gRPC target container, publish event, verify retries + DLQ. Restart target, verify subsequent deliveries succeed.
- **Admin API down:** stop admin service, verify ingest and delivery continue operating with cached config. Restart admin, verify config polling resumes.

### Commands
```bash
# All unit tests
go test ./internal/ingest/... ./internal/delivery/... -v -count=1

# With race detector
go test ./internal/ingest/... ./internal/delivery/... -race -v -count=1

# Specific test
go test ./internal/delivery/... -run TestFilterMatching -v
go test ./internal/ingest/... -run TestPublishHandler -v

# Integration tests (requires docker-compose up)
go test ./tests/... -tags=integration -v -count=1 -timeout=120s

# Race detector on integration
go test ./tests/... -tags=integration -race -v -count=1 -timeout=120s
```

---

## Benchmarks + "Success"

### Ingest Throughput
- **What to measure:** events/second through `POST /v1/events` end-to-end (HTTP request to Kafka broker ack).
- **Target:** >= 10,000 events/s locally with p95 latency < 20ms.
- **Benchmark command:**
  ```bash
  # Go benchmark (unit-level, mock Kafka)
  go test ./internal/ingest/... -bench BenchmarkPublishHandler -benchmem -benchtime=10s

  # Load test (integration, real Kafka)
  hey -n 100000 -c 50 -m POST \
    -H "Content-Type: application/json" \
    -D tests/testdata/event.json \
    http://localhost:8081/v1/events?topic=bench-topic
  ```

### Delivery Throughput
- **What to measure:** events/second from Kafka consume to gRPC target ack (excluding target processing time).
- **Target:** >= 5,000 events/s per subscription with p95 < 50ms (using a fast echo target that immediately acks).
- **Benchmark command:**
  ```bash
  # Go benchmark (unit-level, mock consumer + mock gRPC)
  go test ./internal/delivery/... -bench BenchmarkDeliveryWorker -benchmem -benchtime=10s

  # Integration: pre-populate Kafka topic with 100k messages, start delivery, measure throughput via Prometheus metrics
  ```

### Memory
- **Target:** steady state < 256 MB per service under sustained load.
- **Measure via:** `go tool pprof` heap profile during load test.

### Success Criteria Summary
| Metric | Target |
|--------|--------|
| Ingest throughput | >= 10,000 events/s |
| Ingest p95 latency | < 20ms |
| Delivery throughput (per sub) | >= 5,000 events/s |
| Delivery p95 latency (excl. target) | < 50ms |
| Memory per service | < 256 MB |

---

# Please produce (no code yet):

## 1) Recommended API Surface

**Ingest Service (1 endpoint + health/metrics):**

| # | Method | Path | Behavior |
|---|--------|------|----------|
| 1 | POST | `/v1/events?topic={name}` | Validate envelope, produce to Kafka, return partition/offset |
| 2 | GET | `/healthz` | Health check (includes Kafka connectivity status) |
| 3 | GET | `/metrics` | Prometheus metrics |

**Delivery Service (health/metrics only -- no external API):**

| # | Method | Path | Behavior |
|---|--------|------|----------|
| 1 | GET | `/healthz` | Health check (includes active subscription count) |
| 2 | GET | `/metrics` | Prometheus metrics |

**gRPC target contract (defined by ARCH.md):**
- `target.v1.EventReceiver/ReceiveEvent` -- subscribers implement this.

## 2) Folder Structure

```
pubsub-router/
|-- cmd/
|   |-- ingest/
|   |   |-- main.go              # Ingest service entrypoint
|   |-- delivery/
|   |   |-- main.go              # Delivery service entrypoint
|-- internal/
|   |-- ingest/
|   |   |-- handler.go           # HTTP handler for POST /v1/events
|   |   |-- handler_test.go
|   |   |-- producer.go          # Kafka producer wrapper
|   |   |-- producer_test.go
|   |   |-- validation.go        # Envelope validation
|   |   |-- validation_test.go
|   |-- delivery/
|   |   |-- manager.go           # Subscription lifecycle manager
|   |   |-- manager_test.go
|   |   |-- worker.go            # Per-subscription consumer + delivery loop
|   |   |-- worker_test.go
|   |   |-- filter.go            # Attribute filter matching
|   |   |-- filter_test.go
|   |   |-- retry.go             # Retry backoff calculation
|   |   |-- retry_test.go
|   |   |-- dlq.go               # DLQ producer
|   |   |-- dlq_test.go
|   |   |-- grpc_client.go       # gRPC client connection pool
|   |   |-- grpc_client_test.go
|   |-- core/
|   |   |-- topic.go             # Topic struct (shared)
|   |   |-- subscription.go      # Subscription struct (shared)
|   |   |-- event.go             # Event envelope struct + validation (shared)
|   |-- config/
|   |   |-- config.go            # Shared config loading (env vars)
|   |-- metrics/
|   |   |-- metrics.go           # Prometheus metric definitions
|-- proto/
|   |-- target/v1/
|   |   |-- target.proto         # EventReceiver service definition
|-- tests/
|   |-- testdata/
|   |   |-- event.json           # Sample event for benchmarks/integration
|   |-- integration_test.go      # End-to-end integration tests
```

## 3) Step-by-step Task Plan

See "Tighten the plan into 5-12 small tasks" below.

## 4) Benchmark Plan

See **Benchmarks + "Success"** section above. Success = ingest >= 10k events/s (p95 < 20ms); delivery >= 5k events/s per subscription (p95 < 50ms); memory < 256 MB per service.

---

# Tighten the plan into 5-12 small tasks (STRICT)

### Task 1: Ingest Service -- Envelope Validation + HTTP Handler
- **Outcome:** Ingest HTTP handler parses JSON body, validates envelope (required fields, size limits, auto-fill `id`/`time`), resolves topic from query param or header, returns structured errors. Uses a mock producer interface. Health endpoint.
- **Files to create/modify:** `cmd/ingest/main.go`, `internal/ingest/handler.go`, `internal/ingest/handler_test.go`, `internal/ingest/validation.go`, `internal/ingest/validation_test.go`, `internal/core/event.go`
- **Verification:**
  ```bash
  go test ./internal/ingest/... -v -count=1
  go test ./internal/ingest/... -race -count=1
  go vet ./internal/ingest/...
  ```
- **Commit message:** `feat(ingest): HTTP handler with envelope validation and topic resolution`

### Task 2: Ingest Service -- Kafka Producer + Config Poller
- **Outcome:** Kafka producer wrapper (synchronous produce with `franz-go`, returns partition/offset). Config poller that refreshes topic cache from admin API every 5s via config version endpoint. Wires producer into handler. Prometheus metrics for ingest.
- **Files to create/modify:** `internal/ingest/producer.go`, `internal/ingest/producer_test.go`, `internal/ingest/config_poller.go`, `internal/metrics/metrics.go` (ingest metrics)
- **Verification:**
  ```bash
  go test ./internal/ingest/... -v -count=1
  go build ./cmd/ingest/...
  # Manual: docker-compose up kafka admin; run ingest; curl POST /v1/events
  ```
- **Commit message:** `feat(ingest): Kafka producer, config poller, and Prometheus metrics`

### Task 3: Delivery Service -- Subscription Manager + Filter
- **Outcome:** Subscription manager polls admin API config version, fetches subscriptions on change, diffs against in-memory state, starts/stops placeholder consumer goroutines. Attribute filter matching function. Health endpoint.
- **Files to create/modify:** `cmd/delivery/main.go`, `internal/delivery/manager.go`, `internal/delivery/manager_test.go`, `internal/delivery/filter.go`, `internal/delivery/filter_test.go`
- **Verification:**
  ```bash
  go test ./internal/delivery/... -run "TestManager|TestFilter" -v -count=1
  go test ./internal/delivery/... -race -count=1
  ```
- **Commit message:** `feat(delivery): subscription manager with config polling and filter matching`

### Task 4: Delivery Service -- Worker + Retry + DLQ
- **Outcome:** Delivery worker goroutine: Kafka consumer loop, gRPC delivery call, retry with exponential backoff + jitter, DLQ production on exhaustion. gRPC client connection management. Prometheus metrics for delivery.
- **Files to create/modify:** `internal/delivery/worker.go`, `internal/delivery/worker_test.go`, `internal/delivery/retry.go`, `internal/delivery/retry_test.go`, `internal/delivery/dlq.go`, `internal/delivery/dlq_test.go`, `internal/delivery/grpc_client.go`, `internal/delivery/grpc_client_test.go`, `internal/metrics/metrics.go` (delivery metrics)
- **Verification:**
  ```bash
  go test ./internal/delivery/... -v -count=1
  go test ./internal/delivery/... -race -count=1
  go build ./cmd/delivery/...
  ```
- **Commit message:** `feat(delivery): worker with gRPC push, retries, backoff, and DLQ`

### Task 5: Integration Tests + End-to-End Validation
- **Outcome:** Integration test suite (build tag `integration`) covering: publish-to-delivery flow, filter matching, retry + DLQ, disable/enable subscription, Kafka unavailability. Sample event test data.
- **Files to create/modify:** `tests/integration_test.go`, `tests/testdata/event.json`
- **Verification:**
  ```bash
  docker-compose -f deployments/docker-compose.yml up -d
  go test ./tests/... -tags=integration -v -count=1 -timeout=120s
  ```
- **Commit message:** `test(ingest,delivery): end-to-end integration tests`

### Task 6: Benchmarks + Load Testing
- **Outcome:** Go benchmarks for ingest handler and delivery worker. Load test script using `hey`. Verify throughput targets (ingest >= 10k events/s, delivery >= 5k events/s).
- **Files to create/modify:** `internal/ingest/benchmark_test.go`, `internal/delivery/benchmark_test.go`, `tests/loadtest.sh`
- **Verification:**
  ```bash
  go test ./internal/ingest/... -bench BenchmarkPublish -benchmem -benchtime=10s
  go test ./internal/delivery/... -bench BenchmarkDelivery -benchmem -benchtime=10s
  # Integration load test
  docker-compose up -d && bash tests/loadtest.sh
  ```
- **Commit message:** `perf(ingest,delivery): benchmarks and load test script`

---

### Top 3 Risks/Unknowns

**Risk 1: `franz-go` synchronous produce latency under load -- can we hit 10k events/s with sync acks?**
- Validation: Write a quick Go benchmark that produces 10k messages synchronously to a local Kafka (docker). Measure throughput and p95 latency. If sync is too slow, switch to async produce with a flush interval (trades latency for throughput).
- Time: ~10 minutes.

**Risk 2: gRPC client connection lifecycle -- stale connections when targets restart, DNS changes.**
- Validation: Write a test that creates a gRPC client, connects to a target, kills the target, waits, restarts the target, sends another request. Verify `franz-go` reconnect behavior. Confirm `grpc.WithDefaultServiceConfig` with retry policy and `dns:///` resolver handles it.
- Time: ~15 minutes.

**Risk 3: Delivery worker blocking on slow target prevents Kafka heartbeats, causing consumer group rebalance.**
- Validation: Configure a Kafka consumer with `session.timeout.ms=30s` (default). Set a gRPC target to sleep 25s. Verify the consumer does not get kicked from the group. If it does, increase `session.timeout.ms` or add a background heartbeat goroutine.
- Time: ~10 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Ingest/Delivery

### Coding Style
- Ingest HTTP handler goes in `internal/ingest/handler.go`. Single function `handlePublish` handles `POST /v1/events`.
- Delivery worker logic in `internal/delivery/worker.go`. One goroutine per subscription; no shared mutable state between workers.
- Use interfaces for Kafka producer (`EventProducer`) and gRPC client (`EventDeliverer`) for testability.
- All retry backoff calculations in `internal/delivery/retry.go` -- never inline backoff logic.
- Error wrapping: always use `fmt.Errorf("context: %w", err)`.
- Logging: use `slog` with structured fields (`slog.String("topic", name)`, `slog.String("subscription_id", id)`).

### Dev Commands
```bash
go test ./internal/ingest/... -v -count=1          # ingest unit tests
go test ./internal/delivery/... -v -count=1         # delivery unit tests
go test ./internal/ingest/... ./internal/delivery/... -race -count=1  # race detector
go test ./tests/... -tags=integration -v -timeout=120s  # integration tests
go test ./internal/ingest/... -bench . -benchmem     # ingest benchmarks
go build ./cmd/ingest/...                             # build ingest binary
go build ./cmd/delivery/...                           # build delivery binary
```

### Before You Commit Checklist
- [ ] `go test ./internal/ingest/... ./internal/delivery/... -race` passes
- [ ] `go vet ./internal/ingest/... ./internal/delivery/...` passes
- [ ] All validation edge cases have unit tests
- [ ] Filter logic changes have corresponding `filter_test.go` updates
- [ ] Retry/backoff changes have corresponding `retry_test.go` updates
- [ ] Prometheus metric names follow convention: `ingest_*` / `delivery_*`
- [ ] No hardcoded timeouts -- use config values

### Guardrails
- Never commit Kafka offsets before delivery is confirmed (ack, filter skip, or DLQ route).
- Never bypass envelope validation -- all input goes through `validation.go`.
- Kafka topic names must always use the `pubsub.` prefix.
- DLQ topic names must follow `pubsub.<topic_name>.dlq.<subscription_id>`.
- Consumer group names must use `sub-` prefix.
- gRPC target timeout must be configurable, not hardcoded.
- No blocking the config poller goroutine -- it must always be able to detect subscription changes.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Ingest/Delivery

### Flow / Architecture
- Ingest is a stateless HTTP gateway: validate envelope, resolve topic, produce to Kafka, return offset.
- Delivery is a long-running consumer service: one goroutine per subscription, each with its own Kafka consumer group.
- Config discovery is polling-based: both services poll `GET /v1/admin/config/version` every 5s and reload on change.
- Event lifecycle: publisher HTTP POST -> ingest validation -> Kafka produce -> delivery consume -> filter check -> gRPC push (with retries) -> ack/DLQ.

### Key Engineering Decisions + Tradeoffs
- Synchronous Kafka produce in ingest: simpler, guarantees durability before returning 200, but limits throughput vs async. Acceptable for MVP.
- In-memory retry (no retry topic or external store): simplest approach, retry state dies with the process but at-least-once semantics recover via uncommitted offset. Avoids operational complexity.
- Sequential per-partition processing in delivery: guarantees ordering within a partition key, but one slow message blocks subsequent messages on the same partition. Acceptable trade-off for correctness.
- No internal buffering in ingest: publisher is the backpressure mechanism. If Kafka is slow, HTTP clients see higher latency / 503s. Keeps system predictable.
- gRPC client connection pooling: one connection per unique target endpoint, not per subscription. Reduces connection count when many subscriptions target the same service.

### Limits of MVP + Next Steps
- No gRPC streaming ingest (add for bulk publishers in v2).
- No parallel delivery within a subscription (add worker pool per partition for throughput in v2).
- No circuit breaker on gRPC targets (add per-subscription circuit breaker to avoid retry storms).
- No delivery attempt persistence (in-memory only; crash loses retry state but at-least-once recovers).
- No rate limiting on ingest or delivery (add per-topic / per-subscription rate limits).
- No TLS for gRPC connections (add mTLS support for production).

### How to Run Locally + How to Validate
- Start everything: `docker-compose up`.
- Create a topic: `curl -X POST http://localhost:8080/v1/admin/topics -d '{"name":"demo"}'`.
- Create a subscription: `curl -X POST http://localhost:8080/v1/admin/subscriptions -d '{"name":"demo-sub","topic_id":"<id>","target_endpoint":"grpc://echo-target:50051","target_method":"target.v1.EventReceiver/ReceiveEvent"}'`.
- Publish an event: `curl -X POST 'http://localhost:8081/v1/events?topic=demo' -d '{"type":"demo.event","source":"curl","subject":"test-1"}'`.
- Check echo target logs for delivered event.
- Check Grafana at `http://localhost:3000` for ingest/delivery dashboards.
- Run integration tests: `go test ./tests/... -tags=integration -v`.

---

## READY FOR APPROVAL

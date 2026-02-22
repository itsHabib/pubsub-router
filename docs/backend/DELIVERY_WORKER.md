# /docs/backend/DELIVERY_WORKER.md — Delivery Worker Design

> Follows the TEMPLATE.md verbatim.

---

## You are in PLAN MODE.

### Project
I want to build a **Kafka-to-gRPC delivery worker**.

**Goal:** build a **delivery service** in which we **consume events from Kafka per subscription and push them to subscriber gRPC endpoints with retry, DLQ, and attribute filtering**.

### Role + Scope
- **Role:** Delivery Worker
- **Scope:** `internal/delivery/`, `cmd/delivery/main.go`. Does NOT own admin API, ingest, or Kafka topic management.
- **File written:** `/docs/backend/DELIVERY_WORKER.md`
- **No-touch zones:** `internal/admin/`, `internal/ingest/`, `internal/core/`, `internal/config/`, `internal/metrics/`, `proto/`

---

## Functional Requirements

- FR1: For each enabled subscription, consume events from the Kafka topic `pubsub.<topic_name>` using a dedicated consumer group `sub-<subscription_id>`.
- FR2: Per-message attribute filtering (AND logic): events not matching the subscription filter are silently skipped with offset committed.
- FR3: Deliver events via gRPC `ReceiveEvent` with the attempt number included in the request.
- FR4: Retry failed deliveries using exponential backoff with ±10% jitter, up to `retry_max_attempts`.
- FR5: After exhausting retries, route the event to the DLQ topic `pubsub.<topic_name>.dlq.<sub_id>` if DLQ is enabled; otherwise drop.
- FR6: Offset committed only after: successful ack, filter skip, DLQ write, or terminal drop.
- FR7: Subscription lifecycle: consumer goroutine starts on enabled subscription add/update; stops on disable/remove.
- FR8: Config changes propagate within `CONFIG_POLL_INTERVAL_SECONDS` (default 5s) by polling `GET /v1/admin/config/version`.
- Tests required: unit tests for cache diff, retry backoff, filter logic, DLQ routing, dispatcher lifecycle.
- Metrics required: Prometheus counters/histograms on `/metrics`; Grafana dashboard compatible.

## Non-Functional Requirements

- Language/runtime: Go 1.24, franz-go v1.20.7, google.golang.org/grpc v1.79
- Local dev: `docker compose --profile e2e up -d` brings up everything including the delivery service
- Observability: `/metrics` (Prometheus), `/healthz` (health check)
- Safety: at-least-once delivery; retries with capped backoff; DLQ for undeliverable events
- Documentation: this file + inline godoc
- Performance: single Kafka client per subscription; gRPC connection pooled per endpoint

---

## Assumptions / System Model

- Deployment environment: docker-compose locally; Kubernetes later
- Failure modes: process crash (consumer group resumes from committed offset), Kafka unavailable (poll fails with warning, retries next interval), gRPC target down (retry loop with backoff), bad event JSON (skip with warning)
- Delivery guarantees: at-least-once; duplicates possible on crash mid-delivery; consumer must be idempotent
- Multi-tenancy: none for MVP; subscription ID is the unit of isolation

---

## Data Model

- **Subscription** (from `internal/core/subscription.go`)
  - id, name, topic_id, filter (map), target_endpoint (grpc://), target_method, retry_max_attempts (1–20), retry_initial_backoff_ms, retry_max_backoff_ms, retry_backoff_multiplier, dlq_enabled, enabled
- **EventEnvelope** (from `internal/core/event.go`)
  - id, type, source, subject, time, attributes (map), payload (bytes), content_type
- **EventRequest** (proto/target/v1)
  - All EventEnvelope fields + subscription_id + attempt (int32)
- **DLQ Headers**
  - dlq-reason, dlq-attempts, dlq-subscription-id, dlq-timestamp

Config versioning: polls `GET /v1/admin/config/version` → `{config_version, updated_at}`. Full fetch on version bump.

---

## APIs

### Internal HTTP (`:8082`)
- `GET /healthz` — Returns `{"status":"ok"}` with 200
- `GET /metrics` — Prometheus metrics

### gRPC Client (outbound)
- `target.v1.EventReceiver/ReceiveEvent(EventRequest) → EventResponse`
- `EventResponse.ack = true` → success; `ack = false` → nack (retryable)
- gRPC error codes: `UNAVAILABLE`, `DEADLINE_EXCEEDED`, `INTERNAL` → retryable; `INVALID_ARGUMENT`, `NOT_FOUND`, `PERMISSION_DENIED`, `UNIMPLEMENTED` → terminal

### Admin API (consumed)
- `GET /v1/admin/config/version` — version polling
- `GET /v1/admin/subscriptions` — full subscription list on version bump
- `GET /v1/admin/topics` — topic list for ID→name resolution

### Kafka (consumed + produced)
- Consume: `pubsub.<topic_name>` (consumer group `sub-<sub_id>`)
- Produce to DLQ: `pubsub.<topic_name>.dlq.<sub_id>`

---

## Architecture / Component Boundaries

### Components

| Component | File | Responsibility |
|-----------|------|---------------|
| SubscriptionCache | `cache.go` | Polls admin, diffs subscriptions, notifies dispatcher |
| Dispatcher | `dispatcher.go` | Manages consumer goroutine lifecycle |
| Consumer | `consumer.go` | Per-subscription Kafka consumer loop |
| GRPCPool | `grpcclient.go` | Shared gRPC connection pool (one conn per endpoint) |
| DLQWriter | `dlq.go` | Dead-letter queue producer |
| Metrics | `metrics.go` | Prometheus metrics registration |
| Server | `server.go` | HTTP `/healthz` + `/metrics` |
| main | `cmd/delivery/main.go` | Wiring and graceful shutdown |

### Config Change Propagation
1. Admin increments `config_version` on any subscription change.
2. SubscriptionCache polls version every 5s; on bump, fetches all subscriptions + topics.
3. Diff fires onChange callback with added/removed/updated slices.
4. Dispatcher starts/stops/restarts consumer goroutines accordingly.

### Concurrency Model
- One goroutine per active subscription (consumer loop).
- Dispatcher protects `map[subID]cancelFunc` with a mutex.
- GRPCPool uses `sync.RWMutex` for the connection map.
- SubscriptionCache uses `sync.RWMutex` for reads; exclusive lock on update.

### Backpressure
- `PollFetches` blocks until records are available; inline retry inside the consumer loop creates head-of-line blocking within a partition (acceptable for MVP).
- Known limitation: a slow/failing target stalls all messages in that partition for that subscription. v2 will use retry topics.

---

## Correctness Invariants

- A subscription with `enabled=false` receives zero deliveries.
- Offset is committed only after final disposition (ack, filter skip, DLQ write, or terminal drop).
- Retry attempts never exceed `retry_max_attempts`; then event goes to DLQ (if enabled) or is dropped.
- Duplicate delivery is possible on crash before offset commit; downstream must be idempotent.
- Attribute filter applies AND logic: all filter key/value pairs must match event attributes.
- Consumer group `sub-<sub_id>` guarantees that after a restart the consumer resumes from the last committed offset.

---

## Tests

### Unit Tests (`go test ./internal/delivery/... -v -count=1 -race`)

- **cache_test.go**: mock HTTP server returning version bumps; verify onChange fires with correct added/removed/updated diff.
- **retry_test.go**: table-driven backoff values at attempts 1–5 vs expected; retryable vs terminal gRPC codes.
- **consumer_test.go**: mock gRPC client + mock DLQ: ack, nack-then-ack, always-nack→DLQ, filter skip.
- **dispatcher_test.go**: starts consumer on add, stops on disable, restarts on update.
- **grpcclient_test.go**: same endpoint returns same conn, different endpoints get different conns.

### E2E Tests (`bash tests/e2e/run-e2e.sh`)

All 6 scenarios via docker-compose `--profile e2e`:
- `TestGoldenPath` — publish → deliver → verify
- `TestRetryThenSuccess` — fail first N, succeed on N+1
- `TestDLQAfterMaxAttempts` — always fail → verify DLQ metric
- `TestDisableEnableSubscription` — no delivery while disabled
- `TestAttributeFilter` — matching event delivered, non-matching filtered
- `TestInvalidEventRejected` — 400/404 from ingest API

---

## Benchmarks + "Success"

N/A for this MVP. Delivery throughput is constrained by the gRPC target and Kafka partition count, not by the delivery worker itself. A benchmark would require a fast mock target and is deferred to v2.

---

# Recommended API Surface

1. `NewSubscriptionCache(adminURL, pollInterval) *SubscriptionCache`
2. `(*SubscriptionCache).Start(ctx)` — polling loop
3. `(*SubscriptionCache).Subscribe(func(added, removed, updated))` — change callback
4. `NewDispatcher(brokers, pool, dlq, metrics, cache) *Dispatcher`
5. `(*Dispatcher).Start(ctx)` — seed + register callback
6. `(*Dispatcher).Stop()` — cancel all consumers
7. `NewGRPCPool() *GRPCPool` / `(*GRPCPool).Get(endpoint)` / `(*GRPCPool).Close()`
8. `NewDLQWriter(brokers) (*DLQWriter, error)` / `(*DLQWriter).Write(...)`
9. `Backoff(attempt, RetryConfig) time.Duration`
10. `IsRetryable(err, *EventResponse) bool`

---

# Folder Structure

```
internal/delivery/
├── cache.go        # SubscriptionCache + topic name resolver
├── consumer.go     # Per-subscription Kafka consumer loop
├── dispatcher.go   # Goroutine lifecycle manager
├── dlq.go          # Dead-letter queue producer
├── grpcclient.go   # gRPC connection pool
├── metrics.go      # Prometheus metrics
├── retry.go        # Backoff + retryable classification
└── server.go       # HTTP /healthz + /metrics

cmd/delivery/
└── main.go         # Startup wiring + graceful shutdown
```

---

# Task Plan

### Task 1 — Subscription cache + config poller
- **Outcome:** Cache polls admin, diffs subscriptions, fires onChange
- **Files:** `internal/delivery/cache.go`
- **Verify:** `go test ./internal/delivery/... -run TestCache`
- **Commit:** `feat(delivery): add subscription cache with config polling`

### Task 2 — gRPC client pool
- **Outcome:** Lazy-dial, conn reuse, insecure scheme support
- **Files:** `internal/delivery/grpcclient.go`
- **Verify:** `go test ./internal/delivery/... -run TestGRPC`
- **Commit:** `feat(delivery): add gRPC client connection pool`

### Task 3 — Retry policy + DLQ writer
- **Outcome:** Backoff, retryable classification, DLQ produce
- **Files:** `internal/delivery/retry.go`, `internal/delivery/dlq.go`
- **Verify:** `go test ./internal/delivery/... -run TestRetry|TestDLQ`
- **Commit:** `feat(delivery): add retry policy and DLQ writer`

### Task 4 — Kafka consumer loop
- **Outcome:** Per-subscription consumer, filter, retry, DLQ routing
- **Files:** `internal/delivery/consumer.go`
- **Verify:** `go test ./internal/delivery/... -run TestConsumer`
- **Commit:** `feat(delivery): add Kafka consumer with retry and DLQ`

### Task 5 — Dispatcher + metrics
- **Outcome:** Goroutine lifecycle, Prometheus metrics
- **Files:** `internal/delivery/dispatcher.go`, `internal/delivery/metrics.go`
- **Verify:** `go test ./internal/delivery/... -run TestDispatcher`
- **Commit:** `feat(delivery): add dispatcher and Prometheus metrics`

### Task 6 — HTTP server + main
- **Outcome:** /healthz + /metrics, graceful shutdown, full E2E green
- **Files:** `internal/delivery/server.go`, `cmd/delivery/main.go`
- **Verify:** `go build ./cmd/delivery/... && bash tests/e2e/run-e2e.sh`
- **Commit:** `feat(delivery): add HTTP server and main entrypoint`

---

# Top 3 Risks

1. **franz-go consumer group API** — verify `kgo.ConsumerGroup` + `kgo.ConsumeTopics` with `PollFetches`. Mitigate: run minimal consumer smoke test against local Kafka before Task 4.
2. **DLQ topic auto-creation** — Kafka rejects produce to non-existent topic with auto-create disabled. Mitigate: use `kadm.CreateTopics` on first write (same pattern as `kafka_admin.go`); handle TOPIC_ALREADY_EXISTS gracefully.
3. **Head-of-line blocking** — inline retry blocks partition consumer; long backoffs stall all subsequent messages. Acceptable for MVP. Documented above as known limitation.

---

## CLAUDE.md Contributions

### From Delivery

- Delivery consumers are goroutine-per-subscription; keep consumer logic in `consumer.go`, lifecycle in `dispatcher.go`.
- Offset commit happens after final disposition — never before. Do not commit inside the retry loop.
- `IsRetryable` is the single authority for retry vs terminal classification. Do not duplicate gRPC code checks elsewhere.
- Before commit: `go test ./internal/delivery/... -race` must pass.
- No breaking changes to `GRPCPool.Get` signature without updating all callers.

---

## EXPLAIN.md Contributions

- **Flow:** Ingest → Kafka `pubsub.<topic>` → Delivery consumer (per subscription) → filter → retry loop → gRPC push → ack/DLQ
- **Key decisions:** one goroutine per subscription (simple), gRPC pool per endpoint (efficient), offset committed after disposition (at-least-once)
- **Tradeoffs:** head-of-line blocking within a partition for slow targets; duplicates on crash; no ordering across partitions
- **Limits of MVP:** no retry topics, no parallel message processing within a partition, insecure gRPC only
- **Run locally:** `docker compose --profile e2e up -d --build && bash tests/e2e/run-e2e.sh`
- **Validate:** check delivery_success_total, delivery_dlq_total, delivery_filtered_total on `:8082/metrics`

---

## READY FOR APPROVAL

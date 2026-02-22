# /docs/review/DELIVERY_REVIEW.md -- Delivery Worker Review

> Reviewer: Backend Reviewer (Delivery)
> Scope: `pubsub-router/internal/delivery/`, `pubsub-router/cmd/delivery/`
> Date: 2026-02-22

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **message routing system** in which we **accept generic event envelopes via HTTP, route them through Kafka topics, and deliver them to subscriber endpoints (gRPC) with retries, DLQ, and full observability -- all manageable through an Admin UI and API**.

### Role + Scope
- **Role:** Backend Reviewer (Delivery)
- **Scope:** Review delivery worker implementation -- subscription discovery/reload, Kafka consumer/group strategy, gRPC push delivery, retries/backoff/DLQ, concurrency/backpressure, idempotency guidance. I do NOT own admin API, ingest, core models, config, proto definitions, or infrastructure.
- **File written:** `/docs/review/DELIVERY_REVIEW.md`
- **No-touch zones:** do not edit any source code files; review and recommend only.

---

## What Is Working Well

1. **Clean component decomposition.** The delivery package is split into focused files: `cache.go` (subscription discovery), `dispatcher.go` (lifecycle), `consumer.go` (Kafka loop + delivery), `retry.go` (backoff logic), `dlq.go` (dead-letter queue), `grpcclient.go` (connection pool), `metrics.go` (observability), `server.go` (HTTP health/metrics). Each file has a single responsibility and is under 300 lines.

2. **Version-gated config polling.** `SubscriptionCache.poll()` checks `config_version` before fetching subscriptions, avoiding unnecessary HTTP calls and full reloads on every tick. The diff logic (`diffSubscriptions`) correctly detects added, removed, and updated subscriptions.

3. **Correct retry/backoff implementation.** `Backoff()` uses exponential backoff with a configurable multiplier, capped at `MaxBackoffMs`, with +/-10% jitter to prevent thundering herd. `IsRetryable()` correctly classifies gRPC status codes into retryable vs terminal categories, with sensible defaults (unknown codes retry conservatively).

4. **Solid test coverage for core logic.** `retry_test.go` covers backoff calculations at multiple attempt levels and cap behavior, plus table-driven tests for all retryable/terminal gRPC codes. `cache_test.go` validates the onChange callback, version bumping, diff computation, and filter matching (AND logic). These are the right things to test.

5. **At-least-once offset commit semantics.** In `consumer.go`, offsets are committed only after the full `EachRecord` loop completes (after each record has been processed to final disposition -- ack, filter skip, DLQ write, or drop). This correctly implements at-least-once delivery.

6. **Consumer group deletion on subscription removal/disable.** `dispatcher.go:stopConsumerAndDeleteGroup()` deletes the Kafka consumer group when a subscription is removed or disabled, ensuring that when re-added, the consumer starts from the latest offset rather than replaying old messages. This is a thoughtful design choice.

7. **Good Prometheus instrumentation.** Nine metrics covering success, retries, DLQ, filtered events, latency (with outcome label), consumer lag, gRPC call duration, batch size, and retry backoff duration. Labels are by `subscription_id`, enabling per-subscription dashboards.

8. **Graceful shutdown in main.go.** Signal handling cancels the context, stops the dispatcher (which cancels all consumers and waits for them), and shuts down the HTTP server with a timeout. pprof is conditionally enabled.

---

## Top Issues / Risks / Complexity Hotspots

### Issue 1: Head-of-line blocking within a consumer (HIGH)
**Location:** `consumer.go:108-111` (the `EachRecord` loop) and `consumer.go:184-252` (the retry loop with `time.After` sleep).

Records are processed sequentially within a single `PollFetches` batch. If a target is slow or failing, the retry loop (up to 5 attempts with backoff up to 30 seconds) blocks all subsequent records in the batch -- and all future batches for that subscription. A single poison message with `MaxAttempts=5` and `MaxBackoffMs=30000` can block delivery for approximately 60 seconds.

**Risk:** During this blocking period, the Kafka consumer is not calling `PollFetches`, which means no heartbeats are sent to the broker. The default Kafka session timeout is 10 seconds (`session.timeout.ms`). If the retry backoff exceeds this, the consumer will be kicked from the group, triggering a rebalance. On rejoin, uncommitted records will be redelivered, potentially creating an infinite rebalance loop for a persistently failing target.

**Documented as known limitation:** Yes, in `DELIVERY_WORKER.md` ("v2 will use retry topics"). But the rebalance risk from heartbeat starvation is not documented and could cause production incidents.

### Issue 2: DLQWriter `createdTopics` map is not thread-safe (MEDIUM)
**Location:** `dlq.go:49-55`.

`DLQWriter.createdTopics` is a plain `map[string]bool` accessed without synchronization. Although in the current architecture each `Consumer` runs in its own goroutine and each has its own subscription, multiple consumers sharing the same topic name will call `DLQWriter.Write()` concurrently, reading and writing the same `createdTopics` map key. This is a data race.

### Issue 3: GRPCPool never evicts stale connections (MEDIUM)
**Location:** `grpcclient.go:16-19`.

The `GRPCPool` only grows -- connections are added but never removed (except on full `Close()`). If a subscription's `target_endpoint` changes (e.g., from `grpc://old:50051` to `grpc://new:50051`), the old connection remains in the pool forever. Over time, with endpoint churn, this leaks connections and file descriptors.

Additionally, if a target goes down and comes back, the existing `grpc.ClientConn` should reconnect automatically (gRPC handles this), but there is no health checking or connection state monitoring.

### Issue 4: `grpcs://` scheme stripped but insecure credentials always used (MEDIUM)
**Location:** `grpcclient.go:44` and `grpcclient.go:74-77`.

`parseTarget` strips `grpcs://` prefix but the connection is always created with `insecure.NewCredentials()`. A user configuring `grpcs://secure-target:50051` would expect TLS, but will silently get an insecure connection. This is a correctness issue, not just a missing feature.

### Issue 5: Dispatcher uses parent context for handleChanges callback (LOW-MEDIUM)
**Location:** `dispatcher.go:64-66`.

The `Subscribe` callback captures the `ctx` passed to `Start()`. If the cache fires the callback after the parent context is cancelled (e.g., during shutdown), `handleChanges` will attempt operations on a cancelled context. The `stopConsumerAndDeleteGroup` call inside `handleChanges` passes this cancelled context to `admin.DeleteGroups`, which will fail. This is a minor shutdown race but could log confusing error messages.

### Issue 6: No circuit breaker or rate limiting for failing targets (LOW)
**Location:** `consumer.go:184-252`.

If a gRPC target is persistently unavailable, each message goes through the full retry loop before being DLQ'd. With default settings (5 attempts, 30s max backoff), each message takes ~30-60 seconds to process. For a topic with 10k messages in the backlog, draining to DLQ would take hours. There is no fast-fail mechanism to detect a down target and short-circuit retries.

### Issue 7: Missing tests for critical paths (LOW)
**Location:** Test files.

There are no tests for:
- `consumer.go` (the core delivery loop -- processRecord, deliver, routeToDLQ)
- `dispatcher.go` (lifecycle management -- startConsumer, stopConsumer, handleChanges)
- `grpcclient.go` (connection pool -- Get, double-check race, parseTarget)
- `dlq.go` (DLQ write path)
- `server.go` (HTTP endpoints)
- `main.go` (wiring)

The existing tests (`retry_test.go`, `cache_test.go`) cover helper logic well, but the integration of these components is untested.

---

## Simplification Opportunities

1. **Inline retry config defaults.** In `consumer.go:152-169`, retry config defaults are applied every time `deliver()` is called. These defaults should be applied once during subscription creation or cache loading, not on every message. This simplifies the delivery hot path and makes defaults visible in one place.

2. **Merge `matchesFilter` into cache_test.go or consumer_test.go.** The `matchesFilter` function is declared in `consumer.go` but tested in `cache_test.go`. This split is confusing. Either move the function to its own file or colocate its tests with the function.

3. **Remove `topicResolver` interface.** The `topicResolver` interface in `consumer.go:22-24` is declared but never used -- `SubscriptionCache` is used directly via the `Dispatcher`. Dead code should be removed.

4. **Simplify DLQ topic existence check.** The `DLQWriter.ensureTopic` method checks for `TOPIC_ALREADY_EXISTS` by string comparison (`t.ErrMessage == "TOPIC_ALREADY_EXISTS"`). This is fragile. The kadm library exposes `kerr.ErrorForCode` -- use it for reliable error classification.

---

## Suggested Changes (Prioritized)

### P0 -- Must Fix Before Production

**P0-1: Add Kafka consumer session timeout configuration to prevent rebalance during retries.**
- **What:** Configure `kgo.SessionTimeout(60 * time.Second)` (or make it configurable) on the consumer client in `consumer.go:53-60`. This ensures the consumer stays in the group during retry backoff windows.
- **Why:** Without this, the default 10s session timeout will cause consumer group rebalances when retry backoff exceeds 10 seconds, leading to infinite redelivery loops.
- **Verification:** Unit test that creates a consumer with a slow target (backoff > 10s), verify consumer stays in group. Integration test: publish event to always-failing target with max_backoff=15s, verify consumer lag stabilizes (not oscillating from rebalances).
- **Risk of change:** LOW. Adding a session timeout option is additive and does not change existing behavior except extending the timeout.

**P0-2: Add mutex to DLQWriter.createdTopics map.**
- **What:** Add a `sync.Mutex` to `DLQWriter` and lock around reads/writes to `createdTopics` in the `Write` method.
- **Why:** Concurrent map access from multiple consumer goroutines is a data race that can panic the process.
- **Verification:** `go test ./internal/delivery/... -race` (requires a test exercising concurrent DLQ writes). Alternatively, run the full E2E test with `-race` flag.
- **Risk of change:** LOW. Adding a mutex is straightforward and the lock scope is minimal (just the map check/set).

### P1 -- Should Fix Soon

**P1-1: Add unit tests for consumer.go delivery loop.**
- **What:** Create `consumer_test.go` with tests for: (a) successful delivery on first attempt, (b) nack-then-ack on retry, (c) all attempts exhausted with DLQ enabled, (d) all attempts exhausted with DLQ disabled, (e) terminal gRPC error (no retry), (f) filter skip (no gRPC call made), (g) malformed JSON record (skip with warning).
- **Why:** The delivery loop is the most critical path in the system and has zero test coverage.
- **Verification:** `go test ./internal/delivery/... -run TestConsumer -v -race -count=1`
- **Risk of change:** LOW. Adding tests does not change production code.

**P1-2: Add unit tests for dispatcher.go lifecycle management.**
- **What:** Create `dispatcher_test.go` with tests for: (a) start consumer on enabled subscription add, (b) stop consumer on subscription remove, (c) stop and restart consumer on config update, (d) stop consumer and delete group on disable, (e) do not start consumer for disabled subscription.
- **Why:** Dispatcher is the orchestration layer -- bugs here cause consumer leaks or missed deliveries.
- **Verification:** `go test ./internal/delivery/... -run TestDispatcher -v -race -count=1`
- **Risk of change:** LOW. Adding tests does not change production code.

**P1-3: Fix `grpcs://` scheme handling -- either support TLS or reject it.**
- **What:** In `grpcclient.go:Get()`, if the endpoint starts with `grpcs://`, either create the connection with TLS credentials or return an error explaining TLS is not yet supported. Do not silently downgrade to insecure.
- **Why:** Silent security downgrade is a correctness bug that could lead to credentials sent in plaintext.
- **Verification:** Unit test: `GRPCPool.Get("grpcs://host:50051")` returns error or uses TLS. `go test ./internal/delivery/... -run TestGRPC -v`
- **Risk of change:** LOW. For MVP, rejecting `grpcs://` with a clear error is the safest option.

**P1-4: Evict unused connections from GRPCPool.**
- **What:** Add a `Remove(endpoint string)` method to `GRPCPool` that closes and removes the connection for a given endpoint. Call it from the dispatcher when the last subscription using an endpoint is removed.
- **Why:** Prevents file descriptor leaks on endpoint churn.
- **Verification:** Unit test: add connection, remove it, verify it is closed and removed from map. `go test ./internal/delivery/... -run TestGRPCPool -v`
- **Risk of change:** LOW. The dispatcher already tracks subscriptions and can determine when an endpoint is no longer referenced.

### P2 -- Nice to Have

**P2-1: Move retry config defaults to subscription cache load time.**
- **What:** In `cache.go`, when subscriptions are loaded from the admin API, apply default values for zero-valued retry fields. Remove the defaulting logic from `consumer.go:152-169`.
- **Why:** Simplifies the hot path. Makes defaults visible and testable in one place.
- **Verification:** `go test ./internal/delivery/... -run TestCache -v`
- **Risk of change:** LOW. Behavioral no-op if defaults match.

**P2-2: Add a health check that reports active consumer count.**
- **What:** In `server.go`, the `/healthz` endpoint currently returns a static `{"status":"ok"}`. Enhance it to include `{"status":"ok","active_consumers":N}` by querying the dispatcher.
- **Why:** The INGEST_DELIVERY.md doc specifies this behavior. It aids operational debugging.
- **Verification:** `curl http://localhost:8082/healthz` returns consumer count.
- **Risk of change:** LOW. Additive change to health endpoint.

**P2-3: Remove unused `topicResolver` interface.**
- **What:** Delete the `topicResolver` interface at `consumer.go:22-24`.
- **Why:** Dead code. The `SubscriptionCache` is used directly.
- **Verification:** `go build ./internal/delivery/...` compiles.
- **Risk of change:** NONE.

**P2-4: Use `kadm` error types instead of string comparison in DLQ topic creation.**
- **What:** In `dlq.go:93`, replace `t.ErrMessage == "TOPIC_ALREADY_EXISTS"` with proper error type checking using kadm/kerr error codes.
- **Why:** String comparison is fragile across Kafka versions.
- **Verification:** `go test ./internal/delivery/... -run TestDLQ -v`
- **Risk of change:** LOW.

---

## Verification Plan for Each Major Suggestion

| Change | Verification | Time Estimate |
|--------|-------------|---------------|
| P0-1: Session timeout | Integration test: always-failing target, verify no rebalance oscillation in consumer lag metric over 2 minutes | < 15 min |
| P0-2: DLQ mutex | `go test -race` with concurrent DLQ writes test | < 10 min |
| P1-1: Consumer tests | `go test ./internal/delivery/... -run TestConsumer -v -race` | < 30 min to write |
| P1-2: Dispatcher tests | `go test ./internal/delivery/... -run TestDispatcher -v -race` | < 30 min to write |
| P1-3: grpcs:// handling | `go test ./internal/delivery/... -run TestGRPC -v` | < 10 min |
| P1-4: GRPCPool eviction | `go test ./internal/delivery/... -run TestGRPCPool -v` | < 15 min |
| P2-1: Retry defaults | `go test ./internal/delivery/... -run TestCache -v` | < 10 min |
| P2-2: Health check | `curl /healthz` manual check + unit test | < 10 min |
| P2-3: Remove dead code | `go build ./internal/delivery/...` | < 5 min |
| P2-4: kadm error types | `go test ./internal/delivery/... -run TestDLQ -v` | < 10 min |

---

## Risk of Making Each Change

| Change | Risk Level | Rationale |
|--------|-----------|-----------|
| P0-1: Session timeout | LOW | Additive config option, extends existing Kafka setting |
| P0-2: DLQ mutex | LOW | Standard concurrency fix, minimal lock scope |
| P1-1: Consumer tests | NONE | Tests only, no production code changes |
| P1-2: Dispatcher tests | NONE | Tests only, no production code changes |
| P1-3: grpcs:// handling | LOW | Rejecting unsupported scheme is safer than silent downgrade |
| P1-4: GRPCPool eviction | LOW | New method, existing callers opt in |
| P2-1: Retry defaults | LOW | Same defaults, different application point |
| P2-2: Health check | LOW | Additive HTTP response field |
| P2-3: Remove dead code | NONE | Unused interface deletion |
| P2-4: kadm error types | LOW | Better error classification, same behavior |

---

## Tighten the Plan into 4-9 Small Tasks

### Task 1: Fix consumer session timeout and DLQ thread safety (P0)
- **Outcome:** Consumer survives retry backoff without being kicked from the group. DLQ writes are thread-safe.
- **Files to modify:** `internal/delivery/consumer.go` (add `kgo.SessionTimeout`), `internal/delivery/dlq.go` (add `sync.Mutex` around `createdTopics`)
- **Verification:** `go test ./internal/delivery/... -race -v -count=1` and manual E2E test with slow target
- **Commit message:** `fix(delivery): add session timeout and fix DLQ map race condition`

### Task 2: Add consumer.go unit tests (P1)
- **Outcome:** Delivery loop has full test coverage: success, retry, DLQ, terminal error, filter skip, bad JSON.
- **Files to create:** `internal/delivery/consumer_test.go` (with mock gRPC client and mock DLQ writer)
- **Verification:** `go test ./internal/delivery/... -run TestConsumer -v -race -count=1`
- **Commit message:** `test(delivery): add unit tests for consumer delivery loop`

### Task 3: Add dispatcher.go unit tests (P1)
- **Outcome:** Dispatcher lifecycle has test coverage: add, remove, update, disable, enable subscriptions.
- **Files to create:** `internal/delivery/dispatcher_test.go`
- **Verification:** `go test ./internal/delivery/... -run TestDispatcher -v -race -count=1`
- **Commit message:** `test(delivery): add unit tests for dispatcher lifecycle management`

### Task 4: Fix grpcs:// handling and add GRPCPool eviction (P1)
- **Outcome:** `grpcs://` endpoints are rejected with a clear error. GRPCPool supports `Remove()` for connection eviction.
- **Files to modify:** `internal/delivery/grpcclient.go`
- **Files to create:** `internal/delivery/grpcclient_test.go`
- **Verification:** `go test ./internal/delivery/... -run TestGRPC -v -race -count=1`
- **Commit message:** `fix(delivery): reject grpcs scheme and add GRPCPool connection eviction`

### Task 5: Move retry defaults and clean up dead code (P2)
- **Outcome:** Retry config defaults applied at cache load time. Unused `topicResolver` interface removed. DLQ topic existence check uses kadm error types.
- **Files to modify:** `internal/delivery/cache.go`, `internal/delivery/consumer.go`, `internal/delivery/dlq.go`
- **Verification:** `go test ./internal/delivery/... -v -race -count=1`
- **Commit message:** `refactor(delivery): centralize retry defaults and clean up dead code`

### Task 6: Enhance health check with active consumer count (P2)
- **Outcome:** `/healthz` returns `{"status":"ok","active_consumers":N}` by querying the dispatcher.
- **Files to modify:** `internal/delivery/server.go`, `internal/delivery/dispatcher.go` (add `ActiveCount()` method)
- **Verification:** `curl http://localhost:8082/healthz` and unit test
- **Commit message:** `feat(delivery): add active consumer count to health endpoint`

---

### Top 3 Risks/Unknowns

**Risk 1: Kafka session timeout value needs tuning to match retry backoff ceiling.**
- The session timeout must be greater than the maximum possible retry duration for a single message (sum of all backoff sleeps). With default 5 attempts and 30s max backoff, worst case is ~60s. A 90s session timeout provides margin.
- Validation: Configure session timeout = 90s, run E2E test with always-failing target (max_backoff=30s, max_attempts=5). Verify consumer does not rebalance. Time: ~10 minutes.

**Risk 2: Adding mutex to DLQWriter could increase contention under high DLQ volume.**
- Multiple consumers writing to DLQ simultaneously will contend on the mutex. However, the critical section is tiny (map read + conditional set), so contention should be negligible.
- Validation: Benchmark concurrent DLQ writes with 10 goroutines, measure lock contention via `pprof mutex`. Time: ~10 minutes.

**Risk 3: Consumer tests require mock gRPC server and mock Kafka, which adds test infrastructure.**
- Use `google.golang.org/grpc/test/bufconn` for in-process gRPC testing. For Kafka, mock the `PollFetches` behavior by testing `processRecord` directly (it takes a `*kgo.Record`), avoiding the need for a real Kafka client in unit tests.
- Validation: Implement a minimal mock and verify it compiles. Time: ~15 minutes.

---

## CLAUDE.md Contributions

### From Delivery Reviewer

- Delivery consumers use `kgo.SessionTimeout` to survive retry backoff windows -- do not reduce this below the maximum retry duration.
- `DLQWriter` is shared across consumer goroutines -- all shared state must be mutex-protected.
- `GRPCPool` connections are never evicted automatically -- use `Remove()` when an endpoint is no longer referenced.
- `IsRetryable` in `retry.go` is the single source of truth for retry vs terminal classification. Do not duplicate gRPC error handling elsewhere.
- Before commit: `go test ./internal/delivery/... -race -v -count=1` must pass.
- Never commit Kafka offsets before delivery reaches final disposition (ack, filter skip, DLQ write, or terminal drop).

---

## EXPLAIN.md Contributions

### From Delivery Reviewer

- **Flow:** SubscriptionCache polls admin API -> diffs subscriptions -> Dispatcher starts/stops Consumer goroutines -> Consumer calls PollFetches -> filters -> retry loop -> gRPC push -> ack or DLQ
- **Key decisions:** one goroutine per subscription for isolation; gRPC connection pooling per endpoint; inline retry with exponential backoff (no retry topics for MVP)
- **Tradeoffs:** head-of-line blocking within a subscription during retries (acceptable for MVP, documented); at-least-once semantics require idempotent consumers
- **Limits:** no circuit breaker, no parallel message processing within a partition, no TLS for gRPC, no connection eviction from pool
- **Idempotency:** consumers should deduplicate using `event.id + subscription_id`; the system propagates `event.id` through the full pipeline but does not enforce deduplication
- **Run locally:** `docker compose --profile e2e up -d --build && bash tests/e2e/run-e2e.sh`
- **Validate:** check `delivery_success_total`, `delivery_dlq_total`, `delivery_consumer_lag` on `:8082/metrics`

---

## READY FOR APPROVAL

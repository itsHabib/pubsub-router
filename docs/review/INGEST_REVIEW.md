# /docs/review/INGEST_REVIEW.md -- Ingest Service Review

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **code review of the Ingest service** in the Kafka-backed Pub/Sub Router.

**Goal:** review the **Ingest service** to identify issues, risks, simplification opportunities, and produce a prioritized set of actionable improvements.

### Role + Scope (fill in)
- **Role:** Backend Reviewer (Ingest)
- **Scope:** Envelope validation logic, routing / topic-lookup logic, Kafka producer usage (configuration, error handling, ack strategy), backpressure and failure behavior, observability (metrics, tracing, logging), performance hotspots. I do NOT own the Delivery service, Admin API, frontend, or infrastructure.
- **File you will write:** `/docs/review/INGEST_REVIEW.md`
- **No-touch zones:** do not edit any source code files; do not write code.

---

## Files Reviewed

| File | Lines | Purpose |
|------|-------|---------|
| `pubsub-router/internal/ingest/handler.go` | 204 | HTTP handler, metrics registration, publish endpoint, health check |
| `pubsub-router/internal/ingest/validation.go` | 67 | Envelope validation logic |
| `pubsub-router/internal/ingest/producer.go` | 78 | Kafka producer wrapper (franz-go, sync produce) |
| `pubsub-router/internal/ingest/config_poller.go` | 139 | Topic cache with admin API polling |
| `pubsub-router/internal/ingest/handler_test.go` | 301 | Handler unit tests |
| `pubsub-router/internal/ingest/validation_test.go` | 179 | Validation unit tests |
| `pubsub-router/cmd/ingest/main.go` | 83 | Service entrypoint, wiring, graceful shutdown |
| `pubsub-router/internal/core/event.go` | 49 | EventEnvelope struct + core Validate() method |
| `pubsub-router/internal/core/topic.go` | 25 | Topic struct + name validation |
| `pubsub-router/internal/config/config.go` | 47 | Config loading from env vars |
| `pubsub-router/internal/metrics/metrics.go` | 21 | Prometheus registry factory |

---

## What Is Working Well

1. **Clean separation of concerns.** The handler, validation, producer, and config poller are each in their own file with clear responsibilities. The `EventProducer` interface enables clean testing.

2. **Good test coverage for the handler.** `handler_test.go` covers success, topic-from-header, query-param precedence, missing type, unknown topic, oversized payload, Kafka error, auto-fill ID/Time, missing topic, invalid JSON, and healthz. This is solid for an MVP.

3. **Validation is thorough and returns multiple field errors at once.** `ValidateEnvelope` collects all field-level errors into a map rather than failing on the first one, giving callers useful feedback.

4. **Kafka producer configuration is sensible.** `RequiredAcks(AllISRAcks())` ensures durability. `RecordDeliveryTimeout(10s)` prevents indefinite blocking. Using `ProduceSync` is the right choice for a gateway that must confirm writes before returning 200.

5. **Config version polling avoids unnecessary full reloads.** The `TopicCache` first checks the config version endpoint and only fetches the full topic list when the version changes. This reduces load on the admin service.

6. **Comprehensive Prometheus metrics.** Six metrics covering events total, latency, errors, payload sizes, Kafka produce duration, and inflight requests. Labels are appropriate. Custom histogram buckets are tuned for the expected latency range.

7. **Graceful shutdown in main.go.** Signal handling, context cancellation, and `httpServer.Shutdown` with a 10-second timeout are all correct.

8. **Request body size limiting.** `MaxBytesReader` at 2 MB prevents large request abuse before JSON parsing.

---

## Top Issues / Risks / Complexity Hotspots

### Issue 1: Duplicate validation logic between `core.EventEnvelope.Validate()` and `ingest.ValidateEnvelope()`

**Severity: P1**

`core/event.go` has a `Validate()` method that checks `type`, `source`, payload size, and attributes. `ingest/validation.go` has `ValidateEnvelope()` that checks all the same things plus topic, string lengths on `type`/`source`/`subject`/`content_type`, and attribute key/value emptiness. The core `Validate()` is never called by the ingest handler -- `ValidateEnvelope()` is used instead. This creates a maintenance risk: if someone adds a validation rule to `core.Validate()` thinking it applies everywhere, it will silently not apply in the ingest path.

**Risk:** Validation drift between core and ingest. A future contributor may assume `core.Validate()` is the canonical validation and miss ingest-specific checks, or vice versa.

### Issue 2: `id` field is not validated when provided by the caller

**Severity: P1**

The INGEST_DELIVERY.md spec says "`id` if provided must be valid UUID." However, `ValidateEnvelope()` does not validate the `id` field format at all. If a caller sends `"id": "not-a-uuid"`, it is accepted and propagated through Kafka. This violates the stated contract and could cause downstream deduplication issues since consumers are told to use `event.id + subscription_id` as a dedup key.

### Issue 3: `time` field is not validated when provided by the caller

**Severity: P2**

The spec says "`time` if provided must be valid RFC3339." The handler auto-fills `time` if zero, but if the caller provides a non-zero `time` value, no validation occurs. Go's `time.Time` JSON unmarshaling does enforce RFC3339, so invalid strings will cause a JSON parse error, but this surfaces as a generic "Invalid JSON body" error rather than a specific field error.

### Issue 4: Healthz endpoint does not check Kafka connectivity

**Severity: P1**

`handleHealthz` always returns `{"status": "ok"}`. The INGEST_DELIVERY.md spec says healthz should return `{"status": "degraded", "kafka": "unavailable"}` (503) if the Kafka producer cannot connect. The current implementation provides no signal about Kafka health to load balancers or orchestrators.

### Issue 5: Body read error handling has duplicated branches

**Severity: P2**

In `handler.go:106-116`, both the `if` and the implicit `else` of the body read error produce identical responses (413 PAYLOAD_TOO_LARGE with the same error metrics). The `len(body) >= maxRequestBodySize` check is also unreliable because `MaxBytesReader` may return an error with a partially read body of any length. The two branches should be collapsed into one.

### Issue 6: No compression on Kafka producer

**Severity: P1**

`producer.go:33` explicitly sets `kgo.ProducerBatchCompression(kgo.NoCompression())`. For a system targeting 10k events/s with payloads up to 1 MB, this means significant network bandwidth and Kafka storage overhead. The PERF_PLAN.md targets include throughput and latency goals that would benefit from compression (e.g., Snappy or LZ4).

### Issue 7: TopicCache has no metric for poll failures or staleness

**Severity: P2**

When the config poller fails to reach the admin service, it logs a warning but emits no metric. There is no gauge tracking the age of the topic cache or the last successful poll time. Operators cannot easily detect that the ingest service is running with stale configuration.

### Issue 8: No request-scoped logging or request ID

**Severity: P2**

The handler logs only on Kafka produce failure (`slog.Error`). There is no request ID generated or logged, making it difficult to correlate a specific client request with downstream Kafka produce events or error responses. The `envelope.ID` is auto-generated after validation, so it is not available for early error paths.

### Issue 9: `json.NewEncoder(w).Encode(data)` error is silently ignored

**Severity: P2**

In `writeJSON` (`handler.go:202`), the return value of `json.NewEncoder(w).Encode(data)` is not checked. If encoding fails (unlikely but possible with custom types), the client receives a partial or empty response with the status code already written.

### Issue 10: Topic name in error metrics may be user-controlled unsanitized input

**Severity: P1**

In `handler.go:109-113`, `s.errorsTotal.WithLabelValues(topic, ...)` uses the raw `topic` value from the query parameter or header before any validation. If a client sends arbitrary topic strings, this creates unbounded Prometheus label cardinality, which can cause memory exhaustion in Prometheus. The same issue exists on line 122, 134, and 141.

---

## Simplification Opportunities

1. **Consolidate validation.** Remove `core.EventEnvelope.Validate()` or make `ingest.ValidateEnvelope()` delegate to it and add ingest-specific checks on top. This eliminates the duplicate logic.

2. **Collapse body-read error branches.** The two identical branches for body read errors in `handlePublish` can be merged into a single error handler.

3. **Remove the explicit `NoCompression()` and let franz-go use its default**, or switch to `Snappy()` / `LZ4()` for better throughput. This is a one-line change.

4. **Use a sentinel/unknown topic label for pre-validation error metrics.** Replace raw `topic` values in error metric labels with a sanitized version (e.g., if `topicCache.HasTopic(topic)` is false and topic is not empty, use `"_unknown"`).

---

## Suggested Changes Prioritized P0/P1/P2

### P0 (Must fix before production)

| # | Change | Verification | Risk |
|---|--------|-------------|------|
| P0-1 | **Sanitize topic label in Prometheus metrics.** Before using `topic` in any `WithLabelValues` call, check if it is a known topic. If not, use a fixed label like `"_unknown"`. This prevents unbounded cardinality from malicious or misconfigured clients. | Unit test: send request with random topic strings, verify only `"_unknown"` appears in metrics. | Low. Only changes metric label values for invalid requests. |

### P1 (Should fix for MVP quality)

| # | Change | Verification | Risk |
|---|--------|-------------|------|
| P1-1 | **Add healthz Kafka connectivity check.** Extend `handleHealthz` to ping the Kafka producer (e.g., `client.Ping(ctx)` or a lightweight metadata request). Return 503 with `{"status": "degraded"}` if unreachable. | Integration test: stop Kafka, call `/healthz`, expect 503. Start Kafka, expect 200. | Low-medium. Need to ensure the health check does not add latency to every request. Keep it lightweight. |
| P1-2 | **Validate `id` field when provided.** In `ValidateEnvelope`, if `envelope.ID != ""`, validate it as a UUID. | Unit test: send envelope with `"id": "not-a-uuid"`, expect 400. | Low. Only adds a check; valid UUIDs pass through unchanged. |
| P1-3 | **Consolidate validation logic.** Make `ingest.ValidateEnvelope()` the canonical validation and remove `core.EventEnvelope.Validate()` or have it delegate. | Run `go test ./internal/ingest/... ./internal/core/...` -- all existing tests pass. | Low-medium. Need to check if `core.Validate()` is called from any other package. |
| P1-4 | **Enable Kafka compression.** Change `kgo.ProducerBatchCompression(kgo.NoCompression())` to `kgo.ProducerBatchCompression(kgo.SnappyCompression())`. Snappy is CPU-cheap and reduces network/storage overhead. | Benchmark: run ingest throughput test before/after. Verify throughput improves or stays the same with lower network usage. | Low. Snappy is widely supported by Kafka consumers. Ensure delivery consumers handle compressed messages (franz-go handles this transparently). |

### P2 (Nice to have / tech debt)

| # | Change | Verification | Risk |
|---|--------|-------------|------|
| P2-1 | **Add topic cache staleness metric.** Add a Prometheus gauge `ingest_topic_cache_last_success_epoch` updated on each successful poll. Add a counter `ingest_topic_cache_poll_errors_total`. | Unit test: mock admin API to fail, verify counter increments. | Low. Additive change. |
| P2-2 | **Collapse duplicate body-read error branches.** Merge the two identical `if/else` branches in `handlePublish` body-read error handling into one. | Existing tests still pass. | Very low. Pure code cleanup. |
| P2-3 | **Add request ID to log context.** Generate or extract a request ID early in `handlePublish`, add it to `slog` context for all log entries in that request. | Manual verification: publish an event, check logs for request ID. | Very low. Additive. |
| P2-4 | **Check `json.Encode` error in `writeJSON`.** Log a warning if encoding fails (cannot do much else since headers are already sent). | Unit test with a type that fails marshaling. | Very low. |

---

## Verification Plan for Each Major Suggestion

### P0-1: Sanitize topic label
- **How to verify:** Add a test in `handler_test.go` that sends `POST /v1/events?topic=random-garbage-12345`. After the request, scrape metrics from the test registry and assert that the label value used is `"_unknown"` rather than the raw input.
- **Time to verify:** ~10 minutes.

### P1-1: Healthz Kafka check
- **How to verify:** (a) Unit test with a mock producer that exposes a `Ping()` method; test both healthy and unhealthy states. (b) Integration test: `docker-compose up`, stop Kafka, curl `/healthz`, expect 503.
- **Time to verify:** ~15 minutes.

### P1-2: Validate id field
- **How to verify:** Add tests to `validation_test.go`: valid UUID passes, invalid string fails, empty string passes (auto-generated).
- **Time to verify:** ~5 minutes.

### P1-3: Consolidate validation
- **How to verify:** `grep -r "\.Validate()" ./internal/` to find all callers of `core.Validate()`. If none exist outside tests, remove it. Run full test suite.
- **Time to verify:** ~10 minutes.

### P1-4: Enable compression
- **How to verify:** Change the one line, run `go test ./internal/ingest/...`. Run the ingest throughput benchmark and compare against baseline.
- **Time to verify:** ~10 minutes.

---

## Risk of Making Each Change

| Change | Risk Level | Rationale |
|--------|-----------|-----------|
| P0-1: Sanitize topic label | **Low** | Only affects metric labels for invalid/unknown topic requests. No change to request processing logic. |
| P1-1: Healthz Kafka check | **Low-Medium** | Adds a network call in the health path. Must be timeout-bounded (1-2s max) and not block the health endpoint for the full Kafka delivery timeout. |
| P1-2: Validate id field | **Low** | Additive validation. Only rejects previously accepted-but-spec-violating input. Unlikely any real producer sends non-UUID ids. |
| P1-3: Consolidate validation | **Low-Medium** | Requires auditing all callers of `core.Validate()`. If it is used elsewhere (e.g., admin API), need to ensure those paths are not broken. |
| P1-4: Enable compression | **Low** | Snappy is transparent to franz-go consumers. The delivery service already uses franz-go and will decompress automatically. |
| P2-1: Cache staleness metric | **Very Low** | Purely additive metric. |
| P2-2: Collapse error branches | **Very Low** | Code cleanup only. |
| P2-3: Request ID logging | **Very Low** | Additive logging. |
| P2-4: Check json.Encode error | **Very Low** | Additive error logging. |

---

# Tighten the plan into 4-9 small tasks

### Task 1: Sanitize Prometheus metric labels for topic (P0-1)
- **Outcome:** All `WithLabelValues(topic, ...)` calls in `handler.go` use a sanitized topic label. If the topic is not found in the cache and is not empty, use `"_unknown"`. If empty, use `"_missing"`.
- **Files to create/modify:** `internal/ingest/handler.go`, `internal/ingest/handler_test.go`
- **Exact verification command(s):**
  ```bash
  go test ./internal/ingest/... -v -count=1 -run TestHandlePublish
  go vet ./internal/ingest/...
  ```
- **Suggested commit message:** `fix(ingest): sanitize topic label in Prometheus metrics to prevent cardinality explosion`

### Task 2: Add Kafka health check to healthz endpoint (P1-1)
- **Outcome:** `GET /healthz` pings the Kafka producer and returns 503 with `{"status": "degraded", "kafka": "unavailable"}` if unreachable.
- **Files to create/modify:** `internal/ingest/handler.go`, `internal/ingest/producer.go` (add `Ping` to `EventProducer` interface), `internal/ingest/handler_test.go`
- **Exact verification command(s):**
  ```bash
  go test ./internal/ingest/... -v -count=1 -run TestHandleHealthz
  go test ./internal/ingest/... -race -count=1
  ```
- **Suggested commit message:** `feat(ingest): add Kafka connectivity check to healthz endpoint`

### Task 3: Validate UUID format for id field + consolidate validation (P1-2, P1-3)
- **Outcome:** `ValidateEnvelope` rejects non-UUID `id` values. Audit `core.EventEnvelope.Validate()` usage and either remove it or make `ValidateEnvelope` delegate to it, eliminating the duplication.
- **Files to create/modify:** `internal/ingest/validation.go`, `internal/ingest/validation_test.go`, `internal/core/event.go` (potentially remove `Validate()`)
- **Exact verification command(s):**
  ```bash
  go test ./internal/ingest/... ./internal/core/... -v -count=1
  go vet ./internal/ingest/... ./internal/core/...
  ```
- **Suggested commit message:** `fix(ingest): validate UUID format for id field and consolidate envelope validation`

### Task 4: Enable Snappy compression on Kafka producer (P1-4)
- **Outcome:** Producer uses Snappy compression. Reduces network bandwidth and Kafka storage without meaningful CPU cost.
- **Files to create/modify:** `internal/ingest/producer.go`
- **Exact verification command(s):**
  ```bash
  go test ./internal/ingest/... -v -count=1
  go test ./internal/ingest/... -bench BenchmarkPublish -benchmem -benchtime=10s
  ```
- **Suggested commit message:** `perf(ingest): enable Snappy compression on Kafka producer`

### Task 5: Add topic cache observability metrics (P2-1)
- **Outcome:** New Prometheus gauge `ingest_topic_cache_last_success_epoch` and counter `ingest_topic_cache_poll_errors_total` exposed on the `/metrics` endpoint. Operators can alert on stale cache.
- **Files to create/modify:** `internal/ingest/config_poller.go`, `internal/ingest/handler.go` (pass registry to TopicCache)
- **Exact verification command(s):**
  ```bash
  go test ./internal/ingest/... -v -count=1
  # Manual: curl http://localhost:8081/metrics | grep topic_cache
  ```
- **Suggested commit message:** `feat(ingest): add Prometheus metrics for topic cache poll health`

### Task 6: Code cleanup -- collapse error branches, add request ID, fix writeJSON (P2-2, P2-3, P2-4)
- **Outcome:** Merge duplicate body-read error branches. Add request ID to slog context. Check `json.Encode` error in `writeJSON`.
- **Files to create/modify:** `internal/ingest/handler.go`, `internal/ingest/handler_test.go`
- **Exact verification command(s):**
  ```bash
  go test ./internal/ingest/... -v -count=1
  go vet ./internal/ingest/...
  ```
- **Suggested commit message:** `refactor(ingest): clean up error handling, add request ID logging, check JSON encode errors`

---

### Top 3 Risks/Unknowns

**Risk 1: Sanitizing topic labels may break existing Grafana dashboards or alerts that rely on the raw topic name in error metrics.**
- Validation: Check if any Grafana dashboard queries filter by topic on error metrics for unknown topics. If dashboards only filter on known topic names, the change is safe. Review `deployments/grafana/dashboards/` files.
- Time: ~5 minutes.

**Risk 2: Adding `Ping()` to the `EventProducer` interface is a breaking change for any other implementations.**
- Validation: `grep -r "EventProducer" ./internal/` to find all implementations. Currently only `KafkaProducer` and `mockProducer` (in tests). Update both.
- Time: ~5 minutes.

**Risk 3: Removing `core.EventEnvelope.Validate()` may break callers outside the ingest package.**
- Validation: `grep -r "\.Validate()" ./internal/ ./cmd/` to find all call sites. If no callers exist outside tests, removal is safe. If admin API or delivery use it, keep it but document the relationship.
- Time: ~5 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Backend Reviewer (Ingest)

### Coding Style
- All Prometheus metric labels must use bounded values. Never use raw user input (query params, headers) as label values without sanitization.
- Validation logic lives in `internal/ingest/validation.go`. Do not add validation rules to the handler directly.
- The `EventProducer` interface is the seam for testing. All handler tests use a mock producer.

### Dev Commands
```bash
go test ./internal/ingest/... -v -count=1          # ingest unit tests
go test ./internal/ingest/... -race -count=1        # race detector
go vet ./internal/ingest/...                        # static analysis
```

### Before You Commit Checklist
- [ ] All `WithLabelValues` calls use sanitized label values
- [ ] `go test ./internal/ingest/... -race` passes
- [ ] New validation rules have corresponding tests in `validation_test.go`
- [ ] No new Prometheus metrics without updating PERF_PLAN.md

### Guardrails
- Never use raw user input as Prometheus label values.
- Never skip envelope validation -- all input goes through `ValidateEnvelope()`.
- Health endpoint must reflect actual Kafka connectivity, not just return 200.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Backend Reviewer (Ingest)

### Flow / Architecture
- Ingest is a stateless HTTP gateway: validate envelope, resolve topic via cached lookup, produce to Kafka synchronously, return offset.
- Topic cache is refreshed by polling `GET /v1/admin/config/version` every 5s; full topic list fetched only on version change.

### Key Engineering Decisions + Tradeoffs
- Synchronous Kafka produce: guarantees durability before returning 200, but limits throughput vs async. Right trade-off for an MVP gateway.
- Snappy compression recommended for Kafka producer to reduce bandwidth without meaningful CPU cost.
- Prometheus label sanitization is critical for operability -- unbounded cardinality from user input can crash Prometheus.

### Limits of MVP + Next Steps
- No UUID validation on caller-provided `id` field (fix recommended).
- No Kafka health check in `/healthz` (fix recommended).
- No request-scoped logging or tracing (add OpenTelemetry in v2).
- No rate limiting on the ingest endpoint (add per-topic rate limits in v2).

### How to Run Locally + How to Validate
- `docker-compose up` starts Kafka + admin + ingest.
- Publish: `curl -X POST 'http://localhost:8081/v1/events?topic=demo' -d '{"type":"demo.event","source":"curl"}'`.
- Health: `curl http://localhost:8081/healthz`.
- Metrics: `curl http://localhost:8081/metrics`.

---

## READY FOR APPROVAL

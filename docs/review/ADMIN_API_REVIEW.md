# Admin API Review

> Following `/docs/TEMPLATE.md` verbatim.
> - **PLAN MODE** -- no code changes.
> - **4-9 tasks** in the small-tasks section.
> - Ends with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **message routing system** in which we **accept generic event envelopes via HTTP, route them through Kafka topics, and deliver them to subscriber endpoints (gRPC) with retries, DLQ, and full observability -- all manageable through an Admin UI and API**.

### Role + Scope
- **Role:** Reviewer -- Backend Admin API
- **Scope:** Review of the Admin HTTP API (`internal/admin/`, `cmd/admin/`), covering endpoint design, REST conventions, request validation, error handling, persistence/config model, API consistency, testability, and code organization.
- **File written:** `/docs/review/ADMIN_API_REVIEW.md`
- **No-touch zones:** no source code edits.

---

## What Is Working Well

1. **Clean layered architecture.** The code follows a clear handler -> store -> Kafka admin separation. `handler.go` owns HTTP concerns, `store.go` owns persistence, `kafka_admin.go` owns Kafka operations, and `validation.go` owns input validation. Each file has a single responsibility.

2. **Endpoints match the plan exactly.** All 9 CRUD endpoints plus config version, healthz, and metrics are registered in `RegisterRoutes`. The HTTP methods and paths (`POST /v1/admin/topics`, `PATCH /v1/admin/subscriptions/{id}`, etc.) follow REST conventions correctly.

3. **Good use of Go 1.22+ method-prefixed routing.** Routes like `"POST /v1/admin/topics"` and `r.PathValue("id")` leverage the stdlib's native pattern matching without third-party routers.

4. **Consistent error response format.** `writeError` always returns `{error, message, details}` JSON. Error codes (`VALIDATION_ERROR`, `CONFLICT`, `NOT_FOUND`, `INTERNAL_ERROR`, `SERVICE_UNAVAILABLE`) match the documented API contract.

5. **Config versioning works correctly.** `IncrConfigVersion` is called after every mutation (create, update, delete). The `config_meta` table uses a `CHECK (id = 1)` constraint to enforce a singleton row. The polling model is simple and sound.

6. **SQLite setup is solid.** WAL mode enabled via connection string, foreign keys on, `SetMaxOpenConns(1)` to prevent write contention, auto-migration on startup, parameterized queries throughout (no SQL injection risk).

7. **Good test coverage for the critical paths.** Both `store_test.go` and `handler_test.go` cover topic/subscription CRUD, duplicate detection, immutable field rejection, config version incrementing, and health check. Tests use in-memory SQLite and `httptest`, making them fast and self-contained.

8. **Kafka topic creation rollback.** In `handleCreateTopic`, if Kafka topic creation fails after the store insert, the code rolls back by deleting the store entry. This prevents inconsistent state.

9. **Graceful shutdown.** `cmd/admin/main.go` handles SIGINT/SIGTERM, calls `httpServer.Shutdown` with a 10-second timeout, and defers cleanup of store and Kafka client.

---

## Top Issues / Risks / Complexity Hotspots

### Issue 1 (P0): Config version increment is not transactional with the mutation

**Location:** `handler.go:81-104` (and all other mutation handlers)

The store write (e.g., `CreateTopic`) and `IncrConfigVersion` are two separate database calls. If the process crashes or the second call fails, the config version will be stale -- other services will not detect the change. Additionally, errors from `IncrConfigVersion` are only logged, not returned to the caller.

**Risk:** Config staleness causes delivery/ingest services to operate on outdated topic/subscription lists indefinitely until the next mutation succeeds.

### Issue 2 (P0): Delete topic order -- Kafka first, store second -- has no rollback

**Location:** `handler.go:162-180`

`handleDeleteTopic` deletes the Kafka topic first, then deletes from the store. If the store delete fails, the Kafka topic is gone but the store still shows the topic as existing. There is no rollback path (you cannot easily re-create a Kafka topic with the same data). This is the opposite of the create path, which correctly does store-first with Kafka-rollback.

**Risk:** Orphaned store entry pointing to a non-existent Kafka topic. Ingest service would try to publish to a deleted topic.

### Issue 3 (P1): `UpdateSubscription` in store uses unchecked type assertions

**Location:** `store.go:233-256`

Lines like `existing.TargetEndpoint = v.(string)` and `existing.Enabled = v.(bool)` will panic if the JSON-decoded types do not match expectations. While validation in `ValidateSubscriptionPatch` checks some types, a malformed request with `"enabled": "yes"` (string instead of bool) would pass validation and then panic in the store.

**Risk:** Runtime panic on unexpected input types, taking down the server.

### Issue 4 (P1): No Prometheus metrics for API requests

**Location:** `handler.go`, `metrics/metrics.go`

The plan (ADMIN_API.md) specifies "Prometheus counters for API request count (by method, status), request latency histogram, and active topic/subscription gauges." None of these are implemented. The `registry` field exists on `Server` but is never used to register or record any custom metrics. `/metrics` only exposes Go runtime and process collector stats.

**Risk:** No observability into admin API behavior. Cannot detect error spikes, latency degradation, or usage patterns.

### Issue 5 (P1): No validation test file

**Location:** `internal/admin/` directory

The plan calls for `validation_test.go` with dedicated tests for name regex, retry field ranges, and target endpoint URI parsing. This file does not exist. Validation is only tested indirectly through handler tests, which do not cover edge cases (boundary values for retry fields, filter size limits, etc.).

**Risk:** Validation regressions go undetected. Boundary conditions (e.g., retry_max_attempts=0, retry_max_attempts=21, filter with exactly 10 entries vs 11) are untested.

### Issue 6 (P1): `handleUpdateSubscription` returns 500 for not-found

**Location:** `handler.go:299-306`

The store's `UpdateSubscription` returns `(nil, nil)` for a not-found subscription, and the handler checks for this. However, the check happens _after_ the store call. If `GetSubscription` inside the store returns an error, it is returned as 500. But the ordering issue is that the "not found" check (`sub == nil`) on line 305 works correctly. The real issue is that the store's `UpdateSubscription` does a read-modify-write without a transaction, so concurrent updates can race.

**Risk:** Lost updates under concurrent PATCH requests to the same subscription.

### Issue 7 (P2): Duplicate SQL in `ListSubscriptions`

**Location:** `store.go:166-181`

The SELECT column list is duplicated between the `topicID != ""` and `topicID == ""` branches. If a column is added or renamed, both copies must be updated in sync.

### Issue 8 (P2): Validation allows `partitions=0` as an implicit default rather than rejecting it

**Location:** `validation.go:35-36`, `handler.go:64-71`

`ValidateTopicCreate` only checks `partitions < 0`, so `partitions=0` passes validation and then gets silently overridden to 6 in the handler. The plan says partitions default to 6 when _not provided_, but `partitions: 0` is an explicitly provided value that should either be rejected or honored. With the current JSON struct (`int`, not `*int`), there is no way to distinguish "not provided" from "explicitly set to 0".

### Issue 9 (P2): No `kafka_admin_test.go` file

**Location:** `internal/admin/` directory

The plan specifies this file for testing the Kafka admin wrapper with a mock client. It does not exist. The KafkaAdmin struct does not expose an interface, making it hard to mock in handler tests (handlers set `kafkaAdmin` to `nil` in tests to skip Kafka calls entirely).

---

## Simplification Opportunities

1. **Wrap store mutation + config version increment in a single SQL transaction.** This eliminates Issue 1 and makes the invariant "every mutation atomically increments config_version" enforceable at the database level. The store already serializes writes via `SetMaxOpenConns(1)`, so adding `BEGIN/COMMIT` is straightforward.

2. **Fix delete topic order to store-first, Kafka-second.** Matches the create path pattern. If Kafka delete fails, re-insert the store row (or simply leave it and let the operator retry). This is simpler than trying to re-create a Kafka topic.

3. **Extract a `KafkaAdminClient` interface.** Define `type KafkaAdminClient interface { CreateTopic(...) error; DeleteTopic(...) error; Close() }`. Accept this interface in `NewServer` instead of `*KafkaAdmin`. This enables proper mocking in handler tests (instead of `nil` checks throughout) and eliminates the `if s.kafkaAdmin != nil` guards.

4. **Use a single SQL query template for `ListSubscriptions`.** Build the query dynamically with an optional `WHERE topic_id = ?` clause, eliminating the duplicate column list.

5. **Use pointer types for `TopicCreateRequest.Partitions` and `RetentionHours`.** This lets the handler distinguish "not provided" from "explicitly 0" and either reject 0 or apply the default correctly.

---

## Suggested Changes Prioritized

### P0 -- Must Fix Before Merge

**P0-1: Transactional config version increment**
- Wrap every store mutation (CreateTopic, DeleteTopic, CreateSubscription, UpdateSubscription, DeleteSubscription) and its corresponding `IncrConfigVersion` call in a single SQL transaction.
- Return the error from `IncrConfigVersion` to the caller (do not swallow it).
- **Verification:** Add a store test that creates a topic and verifies config_version incremented in a single call. Add a test that simulates a failure mid-transaction and verifies config_version did NOT increment.
- **Risk of change:** Low. SQLite transactions are well-understood. Only touches `store.go` and `handler.go`.

**P0-2: Fix delete topic ordering**
- Change `handleDeleteTopic` to delete from the store first, then delete the Kafka topic. If Kafka delete fails, roll back the store deletion.
- **Verification:** Review the handler test for delete topic. Add a test with a mock KafkaAdmin that returns an error and verify the topic is still in the store.
- **Risk of change:** Low. Mirrors the existing create-topic pattern.

### P1 -- Should Fix Soon

**P1-1: Guard against type assertion panics in `UpdateSubscription`**
- Use type-safe extraction with `ok` checks for all fields in `store.go:UpdateSubscription`. Return an error instead of panicking on unexpected types.
- **Verification:** Add a store test that passes a `map[string]any{"enabled": "not-a-bool"}` and verifies it returns an error (not a panic).
- **Risk of change:** Low. Localized to one function.

**P1-2: Add Prometheus metrics for API requests**
- Register a `http_requests_total` counter (labels: method, path, status) and a `http_request_duration_seconds` histogram. Add middleware to record these on every request. Register topic and subscription count gauges.
- **Verification:** `curl /metrics` after a few API calls and verify counters appear. Add a handler test that checks metrics are incremented.
- **Risk of change:** Low. Additive change; no existing behavior modified.

**P1-3: Add `validation_test.go`**
- Create dedicated tests for `ValidateTopicCreate`, `ValidateSubscriptionCreate`, `ValidateSubscriptionPatch` covering boundary values, valid/invalid names, filter limits, retry field ranges, target endpoint scheme validation.
- **Verification:** `go test ./internal/admin/... -run TestValidat -v`
- **Risk of change:** None. Pure addition.

**P1-4: Extract `KafkaAdminClient` interface**
- Define the interface in `kafka_admin.go`. Accept it in `NewServer`. Remove `nil` checks in handlers. Use the interface for test mocks.
- **Verification:** Existing handler tests pass (with a no-op mock instead of `nil`). `go test ./internal/admin/... -v`
- **Risk of change:** Low. Interface extraction is mechanical.

### P2 -- Nice to Have

**P2-1: Use `*int` for optional topic creation fields**
- Change `TopicCreateRequest.Partitions` and `RetentionHours` from `int` to `*int`. Apply defaults only when `nil`. Reject explicit 0 in validation.
- **Verification:** Handler test: `{"name":"test","partitions":0}` returns 400.
- **Risk of change:** Low. Localized to validation and handler.

**P2-2: Deduplicate subscription SQL column list**
- Extract the column list into a constant. Use it in both `ListSubscriptions` branches and `GetSubscription`.
- **Verification:** Existing tests pass unchanged.
- **Risk of change:** None.

---

## Verification Plan for Each Major Suggestion

| Change | Verification |
|--------|-------------|
| P0-1: Transactional config version | `go test ./internal/admin/... -run TestStore_TransactionalConfigVersion -v` -- create topic, verify version atomically incremented; simulate failure, verify no version increment |
| P0-2: Delete topic ordering | `go test ./internal/admin/... -run TestHandler_DeleteTopic_KafkaFail -v` -- mock KafkaAdmin returns error, verify topic still in store |
| P1-1: Type assertion safety | `go test ./internal/admin/... -run TestStore_UpdateSubscription_BadTypes -v` -- pass wrong types, verify error not panic |
| P1-2: Prometheus metrics | `go test ./internal/admin/... -run TestHandler_MetricsRecorded -v` -- perform API calls, scrape `/metrics`, verify counters |
| P1-3: Validation tests | `go test ./internal/admin/... -run TestValidat -v` -- all boundary/edge cases covered |
| P1-4: KafkaAdmin interface | `go test ./internal/admin/... -v` -- all existing tests pass with interface-based injection |
| P2-1: Optional field types | `go test ./internal/admin/... -run TestHandler_CreateTopic_ExplicitZeroPartitions -v` |
| P2-2: Deduplicate SQL | `go test ./internal/admin/... -v` -- all existing tests pass unchanged |

---

## Risk of Making Each Change

| Change | Risk | Rationale |
|--------|------|-----------|
| P0-1: Transactional config version | Low | SQLite transaction semantics are well-defined. Only touches store internals and handler error propagation. |
| P0-2: Delete topic ordering | Low | Mirrors existing create pattern. Localized to one handler function. |
| P1-1: Type assertion safety | Low | Purely defensive; adds `ok` checks to existing type assertions. |
| P1-2: Prometheus metrics | Low | Additive middleware. Does not modify existing request handling logic. |
| P1-3: Validation tests | None | Pure test addition. No production code changes. |
| P1-4: KafkaAdmin interface | Low | Mechanical refactor. Interface matches existing concrete methods exactly. |
| P2-1: Optional field types | Low | Changes request struct field types. Localized to validation + handler defaulting. |
| P2-2: Deduplicate SQL | None | String constant extraction. No behavioral change. |

---

## Tighten the Plan into 4-9 Small Tasks

### Task 1: Wrap store mutations in transactions with config version
- **Outcome:** Every store mutation (create/delete topic, create/update/delete subscription) atomically increments `config_version` within a single SQL transaction. Errors from the version increment are propagated.
- **Files to modify:** `internal/admin/store.go`, `internal/admin/handler.go`, `internal/admin/store_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestStore -v -count=1
  go test ./internal/admin/... -run TestHandler -v -count=1
  ```
- **Commit message:** `fix(admin): wrap store mutations + config version in SQL transactions`

### Task 2: Fix delete topic ordering (store-first, Kafka-second)
- **Outcome:** `handleDeleteTopic` deletes from the store first, then deletes the Kafka topic. If Kafka fails, the store deletion is rolled back (re-inserted or wrapped in a transaction that includes the Kafka call result).
- **Files to modify:** `internal/admin/handler.go`, `internal/admin/handler_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestHandler_DeleteTopic -v -count=1
  ```
- **Commit message:** `fix(admin): reorder delete topic to store-first with Kafka rollback`

### Task 3: Extract KafkaAdminClient interface and fix nil guards
- **Outcome:** `KafkaAdminClient` interface defined. `Server` accepts the interface. No more `nil` checks in handlers. Handler tests use a no-op mock.
- **Files to modify:** `internal/admin/kafka_admin.go`, `internal/admin/handler.go`, `internal/admin/handler_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -v -count=1
  ```
- **Commit message:** `refactor(admin): extract KafkaAdminClient interface for testability`

### Task 4: Guard type assertions in store UpdateSubscription
- **Outcome:** All type assertions in `UpdateSubscription` use the two-value form (`v, ok`). Unexpected types return an error instead of panicking.
- **Files to modify:** `internal/admin/store.go`, `internal/admin/store_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestStore_SubscriptionCRUD -v -count=1
  go test ./internal/admin/... -run TestStore_UpdateSubscription_BadTypes -v -count=1
  ```
- **Commit message:** `fix(admin): safe type assertions in subscription update`

### Task 5: Add Prometheus metrics middleware for API requests
- **Outcome:** `http_requests_total` counter and `http_request_duration_seconds` histogram registered and recorded for every API request. Topic and subscription count gauges registered.
- **Files to modify:** `internal/admin/handler.go`, `internal/metrics/metrics.go`, `internal/admin/handler_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestHandler_Metrics -v -count=1
  # Manual: curl localhost:8080/metrics | grep http_requests_total
  ```
- **Commit message:** `feat(admin): Prometheus metrics for API request count and latency`

### Task 6: Add validation_test.go with boundary coverage
- **Outcome:** Dedicated test file covering all validation functions: name regex (valid/invalid), retry field boundaries (min/max/out-of-range), filter size limits (10 entries, 11 entries, empty keys, long values), target endpoint scheme validation.
- **Files to create:** `internal/admin/validation_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestValidat -v -count=1
  ```
- **Commit message:** `test(admin): comprehensive validation tests with boundary coverage`

### Task 7: Use pointer types for optional TopicCreateRequest fields
- **Outcome:** `Partitions` and `RetentionHours` changed to `*int`. Handler applies defaults only when `nil`. Validation rejects explicit zero values.
- **Files to modify:** `internal/admin/validation.go`, `internal/admin/handler.go`, `internal/admin/handler_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestHandler_CreateTopic -v -count=1
  go test ./internal/admin/... -run TestValidat -v -count=1
  ```
- **Commit message:** `fix(admin): use pointer types for optional topic create fields`

### Task 8: Deduplicate subscription SQL column list
- **Outcome:** Subscription column list extracted into a package-level constant. Used in `ListSubscriptions` (both branches) and `GetSubscription`.
- **Files to modify:** `internal/admin/store.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestStore -v -count=1
  ```
- **Commit message:** `refactor(admin): extract subscription SQL column list constant`

---

### Top 3 Risks/Unknowns

**Risk 1: Transaction scope with Kafka calls**
The Kafka admin calls (create/delete topic) happen outside SQLite transactions. If a Kafka call fails after a transaction commits, the system is in an inconsistent state. Mitigation: document the "best effort" nature of Kafka sync; add a reconciliation endpoint or background job that checks Kafka topic existence against the store. Validate in < 15 min by reviewing the failure sequence and adding a handler test.

**Risk 2: SQLite `SetMaxOpenConns(1)` bottleneck under concurrent polling**
Ingest and delivery services poll config version every 5 seconds. If many services read concurrently while the admin is writing, the single connection could become a bottleneck. Validate in < 15 min by writing a Go benchmark with 10 concurrent readers and 1 writer against WAL-mode SQLite with `MaxOpenConns=1`. WAL should handle reads concurrently regardless of connection pool size, but verify. If it is a problem, increase `MaxOpenConns` for read operations or use a separate read connection.

**Risk 3: Patch endpoint raw `map[string]any` typing**
The PATCH endpoint decodes into `map[string]any` and converts types manually. This is fragile and already has the type assertion panic issue (Issue 3). Validate in < 15 min by sending a PATCH with each field set to the wrong type (string for bool, bool for int, etc.) and verifying whether the server panics. If it does, Task 4 is urgent.

---

## CLAUDE.md contributions (do NOT write the file; propose content)

### From Reviewer -- Backend Admin API

#### Coding Style
- Store mutations must always be wrapped in a SQL transaction that includes `IncrConfigVersion`.
- Never use bare type assertions (`v.(T)`). Always use the two-value form (`v, ok := ...(T)`).
- The `KafkaAdminClient` interface must be used for dependency injection in handlers; never pass a concrete `*KafkaAdmin`.
- Error responses must use `writeError` with one of the 5 standard error codes.

#### Dev Commands
```bash
go test ./internal/admin/... -v -count=1          # all admin tests
go test ./internal/admin/... -race -count=1        # race detector
go test ./internal/admin/... -run TestValidat -v   # validation tests only
go build ./cmd/admin/...                            # build admin binary
```

#### Before You Commit Checklist
- [ ] `go test ./internal/admin/... -race` passes
- [ ] `go vet ./internal/admin/...` passes
- [ ] Config version is incremented atomically with every mutation
- [ ] No bare type assertions
- [ ] New endpoints have handler tests AND validation tests
- [ ] API changes reflected in `/docs/backend/ADMIN_API.md`

#### Guardrails
- No breaking API changes without updating ADMIN_API.md and all tests.
- Never swallow errors from `IncrConfigVersion` -- propagate them.
- Kafka topic names must always use the `pubsub.` prefix.
- PATCH validation must reject all immutable fields.

---

## EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

### From Reviewer -- Backend Admin API

#### Flow / Architecture
- Admin service is a single Go binary serving HTTP on :8080 with SQLite persistence and Kafka admin client.
- Handler -> Validation -> Store (SQLite) -> Kafka Admin is the call chain for mutations.
- Config version polling enables eventual consistency with ingest/delivery services (max 5s staleness).

#### Key Engineering Decisions + Tradeoffs
- SQLite with WAL: zero-dependency persistence, concurrent reads, single-writer. Sufficient for MVP admin load.
- `net/http` stdlib with Go 1.22+ routing: no framework dependency, native path parameters.
- Store-first, Kafka-second ordering for create; reverse ordering for delete needs correction.
- Raw `map[string]any` for PATCH: flexible but type-unsafe; should be hardened with safe type extraction.

#### Limits of MVP + Next Steps
- No API authentication/authorization.
- No pagination on list endpoints.
- No custom Prometheus metrics (only Go runtime stats).
- No Kafka admin mock tests.
- Config version increment is not transactional (needs fix).

#### How to Run Locally + How to Validate
- `go run ./cmd/admin/...` starts the admin service on :8080.
- `curl -X POST localhost:8080/v1/admin/topics -d '{"name":"test"}'` creates a topic.
- `curl localhost:8080/v1/admin/config/version` verifies config versioning.
- `go test ./internal/admin/... -v` runs all unit tests.

---

## READY FOR APPROVAL

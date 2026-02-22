# /docs/test/E2E_PLAN.md -- End-to-End Test Harness & Scenarios

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **message routing system** in which we **accept generic event envelopes via HTTP, route them through Kafka topics, and deliver them to subscriber endpoints (gRPC) with retries, DLQ, and full observability -- all manageable through an Admin UI and API**.

### Role + Scope (fill in)
- **Role:** SDET Lead -- End-to-End Test Harness & Scenarios
- **Scope:** Design and specify the E2E test harness, helper clients, fake gRPC receiver, and 6-10 E2E test scenarios that validate the system from an external user perspective (create topic/subscription, publish event, verify delivery, retries, DLQ, metrics). I do NOT own service implementation code, Admin API, Ingest/Delivery logic, docker-compose infrastructure, or frontend.
- **File you will write:** `/docs/test/E2E_PLAN.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** E2E tests validate the full system as an external user: Admin API -> Ingest API -> Kafka -> Delivery -> gRPC target.
- **FR2:** A fake gRPC receiver (echo target) implements `target.v1.EventReceiver/ReceiveEvent`, records all received events, and exposes a query API so tests can assert on deliveries.
- **FR3:** Tests cover the golden path (publish -> deliver), retry semantics, DLQ after max attempts, subscription enable/disable, attribute filtering, and invalid event rejection.
- **FR4:** Tests assert on Prometheus metrics (ingest counts, delivery counts, retry counts, DLQ counts) via the `/metrics` endpoints.
- **FR5:** The test harness runs against a fully-composed docker-compose stack (Kafka, Admin, Ingest, Delivery, fake gRPC target, Prometheus).
- **FR6:** Tests are Go test files with build tag `e2e`, run via `go test`.
- **Tests required:** 8 E2E scenarios (see Tests section below).
- **Metrics required:** assertions on Prometheus counters/gauges as part of E2E scenarios.

## Non-Functional Requirements
- Language/runtime: **Go 1.22+** for all test code and the fake gRPC receiver.
- Local dev: `docker compose --profile e2e up` brings up the full stack including the fake receiver.
- Observability: tests scrape `/metrics` from each service to assert on Prometheus counters.
- Safety: tests are idempotent; each scenario creates its own topic/subscription with unique names, avoiding cross-test interference.
- Documentation: README + CLAUDE.md + EXPLAIN.md contributions.
- Performance: N/A -- E2E tests prioritize correctness and clarity over speed.

---

## Assumptions / System Model
- **Deployment environment:** local docker-compose with an `e2e` profile that adds the fake gRPC receiver container.
- **Failure modes tested:** target returning `always_fail`, target unreachable (simulated by `always_fail` with `fail_code: UNAVAILABLE`), disabled subscription, invalid event payloads.
- **Delivery guarantees:** tests verify at-least-once by asserting the event arrives at the fake receiver (may arrive more than once after restarts; tests assert `>= 1` where appropriate).
- **Multi-tenancy:** none for MVP.
- **Frozen decisions from ARCH.md:** Admin on `:8080`, Ingest on `:8081`, Delivery on `:8082`, fake gRPC target on `:50051`, Prometheus on `:9090`. Kafka topic prefix `pubsub.`, consumer group prefix `sub-`, DLQ topic `pubsub.<topic>.dlq.<sub_id>`.

---

## Data Model (as relevant to your role)

### Fake gRPC Receiver State
The fake receiver records every `ReceiveEvent` call in memory and exposes it via a sidecar HTTP API for test assertions.

| Field | Type | Notes |
|-------|------|-------|
| events_received | []ReceivedEvent | append-only log of all deliveries |
| behavior_mode | string | `success`, `always_fail`, `fail_first_n` (with fail_count), `always_fail` (with fail_code) |

**ReceivedEvent:**
| Field | Type | Notes |
|-------|------|-------|
| event_id | string | from `EventRequest.id` |
| subscription_id | string | from `EventRequest.subscription_id` |
| attempt | int | from `EventRequest.attempt` |
| type | string | event type |
| source | string | event source |
| subject | string | event subject |
| payload | bytes | raw payload |
| received_at | timestamp | server timestamp |

### Fake Receiver HTTP Sidecar API (for test assertions)
| Method | Path | Behavior |
|--------|------|----------|
| GET | `/received?subscription_id=X` | Return all events received for a subscription |
| GET | `/received?event_id=X` | Return all deliveries of a specific event |
| POST | `/behavior` | Set receiver behavior: `{"mode": "success"}`, `{"mode": "always_fail"}`, `{"mode": "fail_first_n", "fail_count": 2}`, `{"mode": "always_fail", "fail_code": "UNAVAILABLE"}` |
| DELETE | `/events` | Clear all recorded events and reset behavior to `success` |

### Validation Rules
- Tests create topics with names like `e2e-<scenario>-<random>` to avoid collisions.
- Tests create subscriptions with names like `e2e-sub-<scenario>-<random>`.
- Each test scenario calls `DELETE /events` on the fake receiver before running.

### Persistence
- No persistence needed; all test state is in-memory on the fake receiver and ephemeral docker volumes.

---

## APIs (as relevant to your role)

The E2E test harness consumes the following APIs (defined in ARCH.md, ADMIN_API.md, INGEST_DELIVERY.md):

### Admin API (consumed by test helper client)
- `POST /v1/admin/topics` -- create topic
- `GET /v1/admin/topics` -- list topics
- `DELETE /v1/admin/topics/{id}` -- delete topic
- `POST /v1/admin/subscriptions` -- create subscription
- `GET /v1/admin/subscriptions/{id}` -- get subscription
- `PATCH /v1/admin/subscriptions/{id}` -- enable/disable subscription
- `DELETE /v1/admin/subscriptions/{id}` -- delete subscription

### Ingest API (consumed by test helper client)
- `POST /v1/events?topic={name}` -- publish event

### Fake Receiver Sidecar API (defined by us)
- `GET /received` -- query received events
- `POST /behavior` -- set receiver behavior mode
- `DELETE /events` -- clear state

### Prometheus Metrics (scraped by test helper)
- `GET http://localhost:8081/metrics` -- ingest metrics
- `GET http://localhost:8082/metrics` -- delivery metrics

---

## Architecture / Component Boundaries (as relevant)

### Components I Own

**E2E Test Package (`tests/e2e/`)**
- Go test files with build tag `e2e`.
- Helper clients for Admin API, Ingest API, and fake receiver sidecar.
- Prometheus metrics scraper/parser for asserting on counter values.
- Test setup/teardown utilities (create/cleanup topics and subscriptions).

**Fake gRPC Receiver (`tests/fake-receiver/`)**
- Implements `target.v1.EventReceiver/ReceiveEvent`.
- Configurable behavior: `success`, `always_fail`, `fail_first_n` (with fail_count), `always_fail` with `fail_code: UNAVAILABLE`.
- HTTP sidecar for querying received events and setting behavior.
- Dockerfile for inclusion in docker-compose.

### Test Flow (per scenario)

```
Test Setup:
  1. DELETE /events on fake receiver (clear state)
  2. POST /behavior on fake receiver (set mode for this test)
  3. POST /v1/admin/topics (create topic with unique name)
  4. POST /v1/admin/subscriptions (create subscription pointing to fake receiver)
  5. Wait up to 10s for delivery service to pick up the new subscription (config poll interval)

Test Action:
  6. POST /v1/events?topic=<name> (publish event(s))

Test Assert:
  7. Poll GET /received?subscription_id=<id> on fake receiver (with timeout + backoff)
  8. Assert on received events (count, order, attempt numbers, payload)
  9. Scrape /metrics from ingest and delivery services
  10. Assert on Prometheus counters (ingest_events_total, delivery_success_total, etc.)

Test Teardown:
  11. DELETE subscription
  12. DELETE topic
```

### Concurrency Model
- Tests run sequentially (`go test` default) to avoid interactions between scenarios sharing the same Kafka/receiver infrastructure.
- Each test uses unique topic/subscription names so parallel execution is possible in the future.

### Timeouts and Polling
- Config propagation delay: up to 5s (delivery service polls admin every 5s).
- Delivery latency: sub-second for ack, seconds for retries with backoff.
- Max wait for delivery assertion: 30s (covers worst-case retry chain).
- Polling interval for assertions: 500ms.

---

## Correctness Invariants (must be explicit)

1. **Golden path delivery.** A published event arrives at the fake receiver exactly once (at-least-once; test asserts `>= 1` delivery). Payload, type, source, subject are preserved.

2. **Retry then success.** When the fake receiver fails the first N-1 attempts (`fail_first_n`) and succeeds on attempt N, exactly N deliveries are recorded. The `attempt` field increments correctly.

3. **DLQ after max attempts.** When the fake receiver is in `always_fail` mode and `retry_max_attempts` is exhausted, the event lands in the DLQ Kafka topic. The fake receiver records exactly `retry_max_attempts` delivery attempts.

4. **Disabled subscription receives zero deliveries.** After disabling a subscription, no events are delivered, regardless of publishing activity. Re-enabling resumes delivery.

5. **Attribute filter correctness.** Only events matching the subscription filter (AND logic) are delivered. Non-matching events are silently skipped.

6. **Invalid event rejection.** Events missing required fields (`type`, `source`) or with oversized payloads are rejected by ingest with appropriate HTTP status codes.

7. **Metrics consistency.** Prometheus counters for ingest events, delivery successes, retries, and DLQ entries match the observed behavior in each scenario.

8. **Ordering within partition key.** Events published with the same `subject` are delivered in order to the fake receiver.

---

## Tests

### Test Runner Design

**Package:** `tests/e2e/`

**Build tag:** `//go:build e2e`

**Helper clients (in `tests/helpers/`):**

1. **`admin_client.go`** -- typed HTTP client for Admin API.
   - `CreateTopic(name string) (*Topic, error)`
   - `DeleteTopic(id string) error`
   - `CreateSubscription(opts SubOpts) (*Subscription, error)`
   - `PatchSubscription(id string, patch map[string]any) (*Subscription, error)`
   - `DeleteSubscription(id string) error`

2. **`ingest_client.go`** -- typed HTTP client for Ingest API.
   - `Publish(topic string, event Event) (*PublishResult, error)`

3. **`receiver_client.go`** -- typed HTTP client for fake receiver sidecar.
   - `ClearEvents() error` -- sends `DELETE /events`
   - `SetBehavior(mode string, failCount int) error`
   - `GetReceived(subscriptionID string) ([]ReceivedEvent, error)`
   - `GetReceivedByEventID(eventID string) ([]ReceivedEvent, error)`
   - `WaitForEvents(subscriptionID string, count int, timeout time.Duration) ([]ReceivedEvent, error)` -- polls until count events received or timeout

4. **`metrics_client.go`** -- Prometheus metrics scraper.
   - `ScrapeCounter(serviceURL, metricName string, labels map[string]string) (float64, error)` -- parses Prometheus text format, returns counter value for given metric + label set
   - `WaitForCounter(serviceURL, metricName string, labels map[string]string, expected float64, timeout time.Duration) error` -- polls until counter reaches expected value

5. **`setup.go`** -- test lifecycle helpers.
   - `SetupScenario(t *testing.T, scenarioName string) *ScenarioContext` -- creates unique topic + subscription, clears receiver via `DELETE /events`, returns context with IDs
   - `TeardownScenario(ctx *ScenarioContext)` -- deletes subscription + topic

**Service addresses (from env or defaults):**
| Service | Default Address |
|---------|----------------|
| Admin API | `http://localhost:8080` |
| Ingest API | `http://localhost:8081` |
| Delivery Metrics | `http://localhost:8082` |
| Fake Receiver Sidecar | `http://localhost:50052` |
| Prometheus | `http://localhost:9090` |

### E2E Scenarios (8 total)

---

#### Scenario 1: Golden Path -- Publish and Deliver

**Goal:** Verify that a single event published to a topic is delivered to the subscription's gRPC target.

**Steps:**
1. Create topic `e2e-golden-<rand>`.
2. Create subscription `e2e-sub-golden-<rand>` targeting fake receiver, default retry/DLQ config, `enabled=true`.
3. Set fake receiver behavior: `success`.
4. Wait for config propagation (poll delivery `/healthz` or sleep 6s).
5. Publish event: `{"type": "test.golden", "source": "e2e", "subject": "gold-1", "payload": "<base64>"}`.
6. Wait for 1 event at fake receiver (timeout 15s).

**Assertions:**
- Fake receiver has exactly 1 event for this subscription.
- `event.type == "test.golden"`, `event.source == "e2e"`, `event.subject == "gold-1"`.
- `event.attempt == 1`.
- Payload bytes match.
- Ingest metric: `ingest_events_total{topic="e2e-golden-<rand>"} >= 1`.
- Delivery metric: `delivery_success_total{subscription_id="<id>"} >= 1`.

---

#### Scenario 2: Retry Then Success

**Goal:** Verify that transient failures trigger retries, and delivery succeeds when the target recovers.

**Steps:**
1. Create topic + subscription with `retry_max_attempts=5`.
2. Set fake receiver behavior: `fail_first_n` with `fail_count=2` (fail first 2 attempts, succeed on 3rd).
3. Publish event.
4. Wait for event delivery (timeout 30s to allow for backoff delays).

**Assertions:**
- Fake receiver has 3 delivery records for this event (attempts 1, 2, 3).
- Attempt 3 has `attempt == 3`.
- Delivery metric: `delivery_retries_total{subscription_id="<id>"} >= 2`.
- Delivery metric: `delivery_success_total{subscription_id="<id>"} >= 1`.
- No DLQ entries (DLQ metric remains 0 for this subscription).

---

#### Scenario 3: DLQ After Max Attempts

**Goal:** Verify that after exhausting all retry attempts, the event is routed to the DLQ topic.

**Steps:**
1. Create topic `e2e-dlq-<rand>` + subscription with `retry_max_attempts=3`, `dlq_enabled=true`.
2. Set fake receiver behavior: `always_fail`.
3. Publish event.
4. Wait for delivery attempts to complete (timeout 30s).

**Assertions:**
- Fake receiver has exactly 3 delivery records for this event (attempts 1, 2, 3).
- No 4th attempt.
- Delivery metric: `delivery_retries_total{subscription_id="<id>"} >= 2` (attempts 2 and 3 are retries).
- Delivery metric: `delivery_dlq_total{subscription_id="<id>"} >= 1`.
- (Stretch) Consume from Kafka DLQ topic `pubsub.e2e-dlq-<rand>.dlq.<sub_id>` and verify the original event payload is intact.

---

#### Scenario 4: Disable and Re-enable Subscription

**Goal:** Verify that a disabled subscription receives zero deliveries, and re-enabling resumes delivery.

**Steps:**
1. Create topic + subscription, `enabled=true`.
2. Set fake receiver behavior: `success`.
3. Publish event A, wait for delivery (confirm golden path works).
4. Disable subscription: `PATCH /v1/admin/subscriptions/{id} {"enabled": false}`.
5. Wait for config propagation (6s).
6. Publish event B.
7. Wait 10s. Assert fake receiver has NOT received event B.
8. Re-enable subscription: `PATCH /v1/admin/subscriptions/{id} {"enabled": true}`.
9. Wait for config propagation (6s).
10. Publish event C.
11. Wait for event C delivery.

**Assertions:**
- After step 3: fake receiver has event A.
- After step 7: fake receiver has only event A (not event B).
- After step 11: fake receiver has event A and event C. Event B may or may not appear (it was published while disabled; depending on offset behavior, it might be delivered when re-enabled, or it might be skipped). The key invariant is: **zero deliveries while disabled**.
- Delivery metric: `delivery_success_total` does not increment during the disabled window.

---

#### Scenario 5: Attribute Filter -- Match and Skip

**Goal:** Verify that subscription filters deliver only matching events (AND logic on attributes).

**Steps:**
1. Create topic + subscription with filter `{"env": "prod", "region": "us-east"}`.
2. Set fake receiver behavior: `success`.
3. Publish event X with `attributes: {"env": "prod", "region": "us-east"}` (matches).
4. Publish event Y with `attributes: {"env": "staging", "region": "us-east"}` (does not match -- `env` differs).
5. Publish event Z with `attributes: {"env": "prod", "region": "us-east", "priority": "high"}` (matches -- extra attrs allowed).
6. Wait for deliveries.

**Assertions:**
- Fake receiver has events X and Z (both match).
- Fake receiver does NOT have event Y.
- Delivery metric: `delivery_filtered_total{subscription_id="<id>"} >= 1` (event Y filtered).
- Delivery metric: `delivery_success_total{subscription_id="<id>"} >= 2` (events X and Z).

---

#### Scenario 6: Invalid Event Rejected at Ingest

**Goal:** Verify that ingest rejects malformed events with appropriate HTTP errors.

**Steps (each is a sub-assertion):**
1. Publish event missing `type` field -> expect `400`.
2. Publish event missing `source` field -> expect `400`.
3. Publish event with payload > 1 MB -> expect `413`.
4. Publish event to non-existent topic -> expect `404`.

**Assertions:**
- Each invalid publish returns the expected HTTP status code.
- Each error response body contains `{"error": "<CODE>", "message": "...", "details": {...}}`.
- Ingest metric: `ingest_errors_total` increments for each rejected event.
- No events delivered to fake receiver (no subscription created; but verify nothing crashes).

---

#### Scenario 7: Ordering Within Partition Key

**Goal:** Verify that events with the same `subject` are delivered in order.

**Steps:**
1. Create topic (1 partition to guarantee single-partition delivery) + subscription.
2. Set fake receiver behavior: `success`.
3. Publish 10 events in sequence, all with `subject: "ord-1"`, payloads labeled `seq-1` through `seq-10`.
4. Wait for all 10 events to arrive at fake receiver.

**Assertions:**
- Fake receiver has all 10 events.
- Events are in order: `seq-1`, `seq-2`, ..., `seq-10` (by `received_at` timestamp or by payload content ordering).

---

#### Scenario 8: DLQ Disabled -- Event Dropped After Max Attempts

**Goal:** Verify that when `dlq_enabled=false` and retries are exhausted, the event is dropped (not routed to DLQ).

**Steps:**
1. Create topic + subscription with `retry_max_attempts=2`, `dlq_enabled=false`.
2. Set fake receiver behavior: `always_fail`.
3. Publish event.
4. Wait for delivery attempts to complete (timeout 20s).

**Assertions:**
- Fake receiver has exactly 2 delivery records (attempts 1 and 2).
- Delivery metric: `delivery_dropped_total{subscription_id="<id>"} >= 1`.
- Delivery metric: `delivery_dlq_total{subscription_id="<id>"} == 0` (no DLQ).
- No message on the DLQ Kafka topic (if we can verify).

---

## Benchmarks + "Success"

**N/A for E2E tests.** E2E tests prioritize correctness over performance. The test suite should complete within 5 minutes on a local machine with docker-compose running. If any single scenario takes more than 60 seconds (excluding setup), investigate whether timeouts or backoff config need adjustment.

---

# Please produce (no code yet):

## 1) Recommended API Surface

The E2E test package does not expose its own APIs. It consumes:

| Consumer | Target API | Purpose |
|----------|-----------|---------|
| `admin_client.go` | `POST/GET/PATCH/DELETE /v1/admin/topics` and `/subscriptions` | Setup/teardown topics and subscriptions |
| `ingest_client.go` | `POST /v1/events?topic=<name>` | Publish events |
| `receiver_client.go` | `GET /received`, `POST /behavior`, `DELETE /events` on fake receiver sidecar | Assert on deliveries, control receiver behavior |
| `metrics_client.go` | `GET /metrics` on ingest (:8081) and delivery (:8082) | Scrape Prometheus counters for assertions |

The **fake gRPC receiver** exposes:
- gRPC on `:50051` -- `target.v1.EventReceiver/ReceiveEvent`
- HTTP sidecar on `:50052` -- `/received`, `/behavior`, `DELETE /events`

## 2) Folder Structure

```
pubsub-router/
|-- tests/
|   |-- e2e/
|   |   |-- e2e_test.go             # Test scenarios (build tag: e2e)
|   |-- helpers/
|   |   |-- admin_client.go         # Admin API helper
|   |   |-- ingest_client.go        # Ingest API helper
|   |   |-- receiver_client.go      # Fake receiver sidecar helper
|   |   |-- metrics_client.go       # Prometheus scraper helper
|   |   |-- setup.go                # Scenario setup/teardown
|   |-- fake-receiver/
|   |   |-- main.go                 # Fake gRPC receiver + HTTP sidecar
|   |   |-- Dockerfile              # Container image for docker-compose
```

Docker-compose additions (e2e profile, in `deployments/docker-compose.yml`):
```yaml
services:
  fake-receiver:
    profiles: ["e2e"]
    build: ../tests/fake-receiver
    ports:
      - "50051:50051"   # gRPC
      - "50052:50052"   # HTTP sidecar
```

## 3) Step-by-step Task Plan

See "Tighten the plan into 4-9 small tasks" below.

## 4) Benchmark Plan

N/A -- see Benchmarks section above.

---

# Tighten the plan into 4-9 small tasks (STRICT)

### Task 1: Fake gRPC Receiver + HTTP Sidecar

- **Outcome:** A standalone Go binary implementing `target.v1.EventReceiver/ReceiveEvent` with configurable behavior modes (`success`, `always_fail`, `fail_first_n`, `always_fail` with `fail_code: UNAVAILABLE`). HTTP sidecar on a separate port for querying received events, setting behavior, and clearing events.
- **Files to create/modify:** `tests/fake-receiver/main.go`, `tests/fake-receiver/Dockerfile`
- **Verification:**
  ```bash
  go build ./tests/fake-receiver/...
  # Manual: run binary, call gRPC method with grpcurl, query HTTP sidecar
  ```
- **Commit message:** `feat(test): fake gRPC receiver with configurable behavior and HTTP sidecar`

### Task 2: Docker-Compose E2E Profile

- **Outcome:** Add an `e2e` profile to `deployments/docker-compose.yml` that includes the fake-receiver container alongside the existing services (Kafka, Admin, Ingest, Delivery, Prometheus). All services network-connected so delivery can reach `fake-receiver:50051`.
- **Files to create/modify:** `deployments/docker-compose.yml` (add `fake-receiver` service under `e2e` profile)
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile e2e up -d
  curl -X DELETE http://localhost:50052/events  # fake receiver sidecar responds
  curl http://localhost:8080/healthz       # admin healthy
  curl http://localhost:8081/healthz       # ingest healthy
  curl http://localhost:8082/healthz       # delivery healthy
  docker compose -f deployments/docker-compose.yml --profile e2e down -v
  ```
- **Commit message:** `feat(test): docker-compose e2e profile with fake gRPC receiver`

### Task 3: E2E Helper Clients (Admin, Ingest, Receiver, Metrics)

- **Outcome:** Go helper packages with typed clients for Admin API, Ingest API, fake receiver sidecar, and a Prometheus metrics scraper. Includes `WaitForEvents` polling helper and `SetupScenario`/`TeardownScenario` lifecycle functions.
- **Files to create/modify:** `tests/helpers/admin_client.go`, `tests/helpers/ingest_client.go`, `tests/helpers/receiver_client.go`, `tests/helpers/metrics_client.go`, `tests/helpers/setup.go`
- **Verification:**
  ```bash
  go vet ./tests/e2e/...
  go build ./tests/e2e/...
  ```
- **Commit message:** `feat(test): E2E helper clients for admin, ingest, receiver, and metrics`

### Task 4: E2E Scenarios 1-4 (Golden Path, Retry, DLQ, Disable/Enable)

- **Outcome:** Go test functions for scenarios 1 through 4: golden path delivery, retry then success, DLQ after max attempts, disable/enable subscription. All using the helper clients from Task 3.
- **Files to create/modify:** `tests/e2e/e2e_test.go`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile e2e up -d
  go test ./tests/e2e/... -tags=e2e -run "TestGoldenPath|TestRetryThenSuccess|TestDLQAfterMaxAttempts|TestDisableEnableSubscription" -v -count=1 -timeout=120s
  docker compose -f deployments/docker-compose.yml --profile e2e down -v
  ```
- **Commit message:** `test(e2e): golden path, retry, DLQ, and disable/enable scenarios`

### Task 5: E2E Scenarios 5-8 (Filter, Invalid Event, Ordering, DLQ Disabled)

- **Outcome:** Go test functions for scenarios 5 through 8: attribute filter match/skip, invalid event rejection, ordering within partition key, and DLQ disabled (event dropped).
- **Files to create/modify:** `tests/e2e/e2e_test.go`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile e2e up -d
  go test ./tests/e2e/... -tags=e2e -run "TestAttributeFilter|TestInvalidEventRejected|TestOrdering|TestDLQDisabledDropped" -v -count=1 -timeout=120s
  docker compose -f deployments/docker-compose.yml --profile e2e down -v
  ```
- **Commit message:** `test(e2e): filter, invalid event, ordering, and DLQ-disabled scenarios`

### Task 6: Metrics Assertions + CI Script

- **Outcome:** Add Prometheus metric assertions to all 8 scenarios (ingest counters, delivery counters, retry counters, DLQ counters). Create a CI-ready script that runs `docker compose up`, waits for health, runs tests, captures results, and tears down.
- **Files to create/modify:** `tests/e2e/e2e_test.go` (update existing scenarios), `tests/e2e/run-e2e.sh`
- **Verification:**
  ```bash
  bash tests/e2e/run-e2e.sh
  # Script exits 0 on success, non-zero on failure
  ```
- **Commit message:** `test(e2e): Prometheus metric assertions and CI runner script`

---

### Top 3 Risks/Unknowns

**Risk 1: Config propagation delay makes tests flaky -- delivery service takes up to 5s to pick up new subscriptions.**
- Validation: In the test helper `SetupScenario`, after creating the subscription, poll `GET /v1/admin/subscriptions/{id}` and then wait a fixed 6s before publishing. If still flaky, increase to 10s or add a delivery service readiness check.
- Time: ~10 minutes.

**Risk 2: Fake receiver behavior mode for `fail_first_n` -- tracking per-event attempt counts correctly when multiple events are in flight.**
- Validation: The fake receiver should track attempt counts per `event_id`, not globally. Write a unit test for the fake receiver logic: send event A (fails), send event A again (succeeds after 2 failures). Verify 3 total records for event A. Key: use `event_id` as the tracking key.
- Time: ~10 minutes.

**Risk 3: Prometheus metric scraping in tests -- text format parsing and label matching may be fragile.**
- Validation: Use `github.com/prometheus/common/expfmt` to parse Prometheus text format. Write a small unit test: parse a sample `/metrics` output, extract a counter with specific labels. If the library works correctly, integrate into `metrics_client.go`.
- Time: ~10 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From SDET Lead

### Coding Style
- E2E test files use build tag `//go:build e2e` -- never mix with unit tests.
- Helper clients go in `tests/helpers/` (shared package, not e2e-only). One file per external service.
- Each test scenario is a single `func TestXxx(t *testing.T)` -- no table-driven tests for E2E (clarity over DRY).
- Use `t.Helper()` in all helper functions.
- Use `t.Cleanup()` for teardown, not `defer` in the test body.
- Polling assertions use `WaitForEvents` / `WaitForCounter` with explicit timeouts, never bare `time.Sleep`.

### Dev Commands
```bash
# Bring up E2E stack
docker compose -f deployments/docker-compose.yml --profile e2e up -d

# Run all E2E tests
go test ./tests/e2e/... -tags=e2e -v -count=1 -timeout=300s

# Run a single scenario
go test ./tests/e2e/... -tags=e2e -run TestGoldenPath -v -count=1 -timeout=60s

# Tear down
docker compose -f deployments/docker-compose.yml --profile e2e down -v

# Full CI script
bash tests/e2e/run-e2e.sh
```

### Before You Commit Checklist
- [ ] `go vet ./tests/e2e/...` passes
- [ ] All E2E tests pass locally: `bash tests/e2e/run-e2e.sh`
- [ ] New scenarios have unique topic/subscription names (no collisions)
- [ ] New scenarios assert on at least one Prometheus metric
- [ ] Fake receiver state is cleared via `DELETE /events` at the start of each test
- [ ] No hardcoded sleep -- use polling helpers with timeouts

### Guardrails
- Never run E2E tests without the full docker-compose stack -- they will fail with connection errors.
- Never share topic/subscription names across test scenarios.
- Always clean up topics and subscriptions in `t.Cleanup()`.
- Fake receiver behavior modes must be set per-test, never rely on default state from a previous test.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From SDET Lead

### Flow / Architecture
- E2E tests validate the full system from outside: Admin API -> Ingest API -> Kafka -> Delivery -> fake gRPC receiver.
- A fake gRPC receiver records all deliveries and exposes an HTTP sidecar for test assertions.
- Docker-compose `e2e` profile adds the fake receiver to the existing stack.
- Tests are Go test files with build tag `e2e`, runnable via `go test` or the `run-e2e.sh` script.

### Key Engineering Decisions + Tradeoffs
- Fake receiver with configurable behavior (`success`/`always_fail`/`fail_first_n`/`always_fail` with `fail_code`) instead of a real downstream service: gives full control over failure scenarios without external dependencies.
- HTTP sidecar on the fake receiver for test queries: simpler than adding a gRPC reflection API or shared state file; tests just use HTTP GET.
- Sequential test execution by default: avoids flakiness from shared Kafka/receiver infrastructure. Parallel execution possible later with per-test isolation.
- Polling-based assertions (not event-driven): simpler, more robust to timing variations; acceptable for E2E where seconds of wait are fine.

### Limits of MVP + Next Steps
- No chaos testing (kill containers mid-test) -- add in v2 with Toxiproxy or Docker API.
- No load/stress E2E tests -- covered by separate benchmarks.
- No multi-subscription-per-topic E2E test (add when fan-out is a priority).
- No TLS testing (all connections are plaintext for MVP).

### How to Run Locally + How to Validate
- `docker compose --profile e2e up -d` to start the stack.
- `go test ./tests/e2e/... -tags=e2e -v -timeout=300s` to run all scenarios.
- `bash tests/e2e/run-e2e.sh` for the full CI workflow (up, test, down).
- Check test output for PASS/FAIL per scenario.

---

## READY FOR APPROVAL

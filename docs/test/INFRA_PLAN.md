# /docs/test/INFRA_PLAN.md -- Test Infrastructure Plan

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **test infrastructure layer** in which we **can run repeatable end-to-end tests against the full system (Admin, Ingest, Delivery, Kafka) using a fake gRPC receiver with failure knobs and a metrics assertion strategy -- all orchestrated via docker-compose profiles**.

### Role + Scope (fill in)
- **Role:** Test Infra
- **Scope:** docker-compose E2E profile (Kafka + all Go services + fake gRPC receiver + optional Prometheus/Grafana), fake gRPC receiver with controllable failure behavior and inspection endpoints, metrics assertion strategy (scrape `/metrics` directly or query Prometheus). I do NOT own the Go service implementations, protobuf definitions, Admin API logic, Ingest/Delivery business logic, or frontend.
- **File you will write:** `/docs/test/INFRA_PLAN.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** A docker-compose `e2e` profile that brings up Kafka (KRaft, no ZooKeeper), Admin service, Ingest service, Delivery service, fake gRPC receiver, and optionally Prometheus + Grafana -- in a single `docker compose --profile e2e up`.
- **FR2:** A fake gRPC receiver that implements `target.v1.EventReceiver/ReceiveEvent` and supports controllable failure modes: fail first N requests, always fail, delay N ms before responding, and succeed (default).
- **FR3:** The fake receiver records all received events in memory and exposes an HTTP inspection API for tests to query delivered events and reset state between test cases.
- **FR4:** A metrics assertion strategy that allows tests to verify Prometheus counters and histograms moved as expected after operations (e.g., `ingest_events_total` incremented, `delivery_success_total` incremented).
- **FR5:** All services must have healthchecks in docker-compose so that dependent services wait for readiness.
- **FR6:** E2E test runs must be isolated and repeatable: state resets between test cases (receiver reset, fresh topics/subscriptions).
- **Tests required:** the infra itself is validated by a smoke test that publishes an event end-to-end and asserts it arrived at the fake receiver.
- **Metrics required:** the fake receiver exposes `/metrics` with `fake_receiver_events_total` and `fake_receiver_errors_total`.

## Non-Functional Requirements
- Language/runtime: **Go 1.22+** for the fake receiver (matches the rest of the project).
- Local dev: `docker compose --profile e2e up` brings up everything needed for E2E tests.
- Observability: `/metrics` on the fake receiver; Prometheus scrapes all services when the `observability` profile is active.
- Safety: fake receiver failure modes are set via HTTP API, not environment variables, so they can be changed between test cases without restarting containers.
- Documentation: README + CLAUDE.md + EXPLAIN.md contributions.
- Performance: N/A -- this is test infrastructure, not on the critical path.

---

## Assumptions / System Model
- **Deployment environment:** local docker-compose only.
- **Failure modes:** the fake receiver simulates target failures; Kafka and Go services are treated as real (not mocked) in E2E tests.
- **Delivery guarantees:** tests validate at-least-once delivery by checking the fake receiver's recorded events.
- **Multi-tenancy:** none.
- **Frozen decisions from ARCH.md:** services listen on Admin :8080, Ingest :8081, Delivery :8082; Kafka :9092; gRPC targets on :50051; Prometheus :9090; Grafana :3000. Protobuf contract is `target.v1.EventReceiver/ReceiveEvent`.

---

## Data Model (as relevant to your role)

### Fake Receiver -- Recorded Event
| Field | Type | Notes |
|-------|------|-------|
| id | string | event envelope `id` from `EventRequest` |
| type | string | event `type` |
| source | string | event `source` |
| subject | string | event `subject` |
| subscription_id | string | from `EventRequest.subscription_id` |
| attempt | int | from `EventRequest.attempt` |
| received_at | timestamp | server-side timestamp when the event was received |
| payload | bytes | raw payload from `EventRequest.payload` |

Stored in an in-memory slice, protected by a mutex. No persistence needed.

### Fake Receiver -- Failure Configuration
| Field | Type | Default | Notes |
|-------|------|---------|-------|
| mode | string | `"success"` | One of: `success`, `fail_first_n`, `always_fail`, `delay` |
| fail_count | int | 0 | For `fail_first_n`: how many requests to fail before succeeding |
| delay_ms | int | 0 | For `delay`: milliseconds to sleep before responding |
| fail_code | string | `"UNAVAILABLE"` | gRPC status code to return on failure: `UNAVAILABLE`, `INTERNAL`, `DEADLINE_EXCEEDED` |

Set via HTTP API. Applies globally to all incoming gRPC calls on the receiver.

### Metrics Snapshot (for assertions)
Tests scrape `/metrics` from services and parse Prometheus exposition format. Key metrics to assert on:

| Service | Metric | Type | Labels |
|---------|--------|------|--------|
| Ingest | `ingest_events_total` | counter | topic, status |
| Ingest | `ingest_latency_seconds` | histogram | topic |
| Ingest | `ingest_errors_total` | counter | topic, error_type |
| Delivery | `delivery_success_total` | counter | topic, subscription_id |
| Delivery | `delivery_retries_total` | counter | topic, subscription_id |
| Delivery | `delivery_dlq_total` | counter | topic, subscription_id |
| Delivery | `delivery_filtered_total` | counter | topic, subscription_id |
| Delivery | `delivery_latency_seconds` | histogram | topic, subscription_id |
| Fake Receiver | `fake_receiver_events_total` | counter | subscription_id |
| Fake Receiver | `fake_receiver_errors_total` | counter | subscription_id, mode |

---

## APIs (as relevant to your role)

### Fake gRPC Receiver -- gRPC API (port 50051)

Implements `target.v1.EventReceiver/ReceiveEvent` as defined in ARCH.md.

Behavior depends on current failure configuration:
- **`success` mode (default):** immediately returns `ack=true`.
- **`fail_first_n` mode:** returns gRPC error (status code from `fail_code`) for the first `fail_count` requests, then switches to `success` mode automatically. The counter is global (not per-event).
- **`always_fail` mode:** always returns gRPC error (status code from `fail_code`).
- **`delay` mode:** sleeps `delay_ms` milliseconds, then returns `ack=true`.

All modes record the received event before applying failure logic (so tests can inspect what was attempted even on failure).

### Fake gRPC Receiver -- HTTP Inspection API (port 50052)

| Method | Path | Body | Response | Notes |
|--------|------|------|----------|-------|
| GET | `/events` | - | `200 { "events": [...] }` | List all recorded events in order |
| GET | `/events?subscription_id=X` | - | `200 { "events": [...] }` | Filter recorded events by subscription ID |
| GET | `/events/count` | - | `200 { "count": N }` | Total recorded event count |
| DELETE | `/events` | - | `204` | Reset: clear all recorded events, reset failure counters |
| GET | `/config` | - | `200 { "mode": "...", ... }` | Get current failure configuration |
| PUT | `/config` | `{ "mode": "fail_first_n", "fail_count": 3, "delay_ms": 0, "fail_code": "UNAVAILABLE" }` | `200 { ... }` | Set failure configuration |
| GET | `/healthz` | - | `200 { "status": "ok" }` | Health check |
| GET | `/metrics` | - | Prometheus exposition format | Prometheus metrics |

### Metrics Assertion Approach

**Primary approach: direct `/metrics` scrape from Go tests.**

Tests use an HTTP client to fetch `GET http://<service>:<port>/metrics` from each service, parse the Prometheus text exposition format, and extract counter/histogram values. This avoids a Prometheus dependency for basic assertions.

Go helper function pattern:
- `scrapeMetric(serviceURL, metricName string, labels map[string]string) (float64, error)` -- fetches `/metrics`, parses text format, returns the value for the given metric+label combination.
- `assertMetricIncremented(t, serviceURL, metricName, labels, baseline, expectedDelta)` -- compares current value to a previously captured baseline.

**Secondary approach (optional): Prometheus query.**

When the `observability` profile is active, Prometheus is running at `:9090`. Tests can query `GET http://localhost:9090/api/v1/query?query=<promql>` for more complex assertions (rates, aggregations). This is optional and only needed for rate-based or windowed assertions that are hard to do with raw counter diffs.

---

## Architecture / Component Boundaries (as relevant)

### docker-compose E2E Profile

```
Profile: e2e
  +------------------+    +------------------+    +------------------+
  |  Kafka (KRaft)   |    |  Admin Service   |    |  Ingest Service  |
  |  :9092           |    |  :8080           |    |  :8081           |
  +------------------+    +------------------+    +------------------+
          |                       |                       |
          |          +------------------+                 |
          +--------->|  Delivery Svc    |<----------------+
                     |  :8082           |
                     +--------+---------+
                              |
                              | gRPC push
                              v
                     +--------+---------+
                     |  Fake Receiver   |
                     |  gRPC  :50051    |
                     |  HTTP  :50052    |
                     +------------------+

Profile: observability (additive, used with e2e)
  +------------------+    +------------------+
  |  Prometheus      |    |  Grafana         |
  |  :9090           |    |  :3000           |
  +------------------+    +------------------+
```

### docker-compose Services Specification

**Service: kafka**
- Image: `bitnami/kafka:3.7` (KRaft mode, no ZooKeeper)
- Ports: `9092:9092`
- Environment: `KAFKA_CFG_NODE_ID=1`, `KAFKA_CFG_PROCESS_ROLES=broker,controller`, `KAFKA_CFG_CONTROLLER_QUORUM_VOTERS=1@kafka:9093`, `KAFKA_CFG_LISTENERS=PLAINTEXT://:9092,CONTROLLER://:9093`, `KAFKA_CFG_LISTENER_SECURITY_PROTOCOL_MAP=PLAINTEXT:PLAINTEXT,CONTROLLER:PLAINTEXT`, `KAFKA_CFG_ADVERTISED_LISTENERS=PLAINTEXT://kafka:9092`, `KAFKA_CFG_CONTROLLER_LISTENER_NAMES=CONTROLLER`, `KAFKA_CFG_AUTO_CREATE_TOPICS_ENABLE=false`
- Healthcheck: `kafka-topics.sh --bootstrap-server localhost:9092 --list` (interval 5s, timeout 10s, retries 10)
- Profiles: `e2e`
- Volumes: `kafka-data:/bitnami/kafka` (named volume for persistence across restarts within a test session)

**Service: admin**
- Build: `../cmd/admin` (Dockerfile in project root, target `admin`)
- Ports: `8080:8080`
- Environment: `ADMIN_DB_PATH=/data/admin.db`, `KAFKA_BROKERS=kafka:9092`
- Healthcheck: `curl -sf http://localhost:8080/healthz` (interval 3s, timeout 5s, retries 10)
- Depends on: `kafka` (service_healthy)
- Profiles: `e2e`
- Volumes: `admin-data:/data`

**Service: ingest**
- Build: `../cmd/ingest` (Dockerfile in project root, target `ingest`)
- Ports: `8081:8081`
- Environment: `KAFKA_BROKERS=kafka:9092`, `ADMIN_API_URL=http://admin:8080`
- Healthcheck: `curl -sf http://localhost:8081/healthz` (interval 3s, timeout 5s, retries 10)
- Depends on: `kafka` (service_healthy), `admin` (service_healthy)
- Profiles: `e2e`

**Service: delivery**
- Build: `../cmd/delivery` (Dockerfile in project root, target `delivery`)
- Ports: `8082:8082`
- Environment: `KAFKA_BROKERS=kafka:9092`, `ADMIN_API_URL=http://admin:8080`
- Healthcheck: `curl -sf http://localhost:8082/healthz` (interval 3s, timeout 5s, retries 10)
- Depends on: `kafka` (service_healthy), `admin` (service_healthy)
- Profiles: `e2e`

**Service: fake-receiver**
- Build: `../tests/fake-receiver` (its own Dockerfile)
- Ports: `50051:50051` (gRPC), `50052:50052` (HTTP inspection API)
- Healthcheck: `curl -sf http://localhost:50052/healthz` (interval 3s, timeout 5s, retries 5)
- Profiles: `e2e`
- No dependencies (stateless, starts fast)

**Service: prometheus** (optional)
- Image: `prom/prometheus:v2.51.0`
- Ports: `9090:9090`
- Volumes: `./prometheus.yml:/etc/prometheus/prometheus.yml:ro`
- Profiles: `observability`
- Depends on: `admin` (service_started), `ingest` (service_started), `delivery` (service_started), `fake-receiver` (service_started)

**Service: grafana** (optional)
- Image: `grafana/grafana:10.4.0`
- Ports: `3000:3000`
- Environment: `GF_SECURITY_ADMIN_PASSWORD=admin`, `GF_AUTH_ANONYMOUS_ENABLED=true`
- Volumes: `./grafana/datasources:/etc/grafana/provisioning/datasources:ro`, `./grafana/dashboards:/etc/grafana/provisioning/dashboards:ro`
- Profiles: `observability`
- Depends on: `prometheus` (service_started)

### Prometheus Scrape Config (prometheus.yml)

```yaml
global:
  scrape_interval: 5s
  evaluation_interval: 5s

scrape_configs:
  - job_name: admin
    static_configs:
      - targets: ['admin:8080']
  - job_name: ingest
    static_configs:
      - targets: ['ingest:8081']
  - job_name: delivery
    static_configs:
      - targets: ['delivery:8082']
  - job_name: fake-receiver
    static_configs:
      - targets: ['fake-receiver:50052']
```

### Fake Receiver Internal Architecture

The fake receiver is a single Go binary running two servers in parallel:
1. **gRPC server on :50051** -- implements `target.v1.EventReceiver/ReceiveEvent`. On each call: record the event, check failure config, apply behavior (fail/delay/succeed), increment metrics.
2. **HTTP server on :50052** -- serves the inspection API (`/events`, `/config`, `/healthz`, `/metrics`). Uses `net/http` stdlib.

Shared state (event store + failure config) is protected by a `sync.RWMutex`. The event store is a simple `[]ReceivedEvent` slice. The failure config is a struct with an atomic request counter for `fail_first_n` mode.

### How Tests Use the Infrastructure

A typical E2E test flow:
1. `docker compose --profile e2e up -d` (all services start, healthchecks pass).
2. Test resets fake receiver state: `DELETE http://localhost:50052/events`.
3. Test configures failure mode (optional): `PUT http://localhost:50052/config`.
4. Test captures metric baselines: scrape `/metrics` from ingest (:8081) and delivery (:8082).
5. Test creates topic + subscription via Admin API (:8080), pointing at `grpc://fake-receiver:50051`.
6. Test publishes event via Ingest API (:8081).
7. Test polls `GET http://localhost:50052/events` (with timeout) until the expected event appears.
8. Test scrapes `/metrics` again and asserts counters incremented by expected deltas.
9. Test cleans up: delete subscription, delete topic, reset receiver.

---

## Correctness Invariants (must be explicit)

1. **Fake receiver records every attempted delivery.** Even when configured to fail, the receiver records the event before returning the error. This allows tests to verify retry behavior (same event delivered multiple times with increasing `attempt` numbers). Test: set `fail_first_n=2`, publish event, verify receiver recorded 3 events (2 failed + 1 success) with `attempt` values 1, 2, 3.

2. **Failure mode changes take effect immediately.** After `PUT /config`, the very next gRPC call uses the new mode. No delay or restart needed. Test: set `always_fail`, send event, verify failure; switch to `success`, send event, verify success.

3. **State reset is complete.** After `DELETE /events`, the event list is empty and the `fail_first_n` request counter resets to zero. Test: record events, reset, verify count is 0, verify `fail_first_n` counter is reset.

4. **Healthchecks prevent premature test execution.** docker-compose `depends_on: service_healthy` ensures Kafka is accepting connections, Admin service can respond to `/healthz`, and the fake receiver is ready before the delivery service starts pushing events. Test: `docker compose --profile e2e up -d`, verify all healthchecks pass before running tests.

5. **Metrics are accurate.** The fake receiver's `fake_receiver_events_total` counter matches the length of the recorded events list. Test: publish N events, verify counter == N, verify `/events` returns N events.

6. **Direct `/metrics` scrape is sufficient for assertions.** Tests can parse Prometheus text format from any service's `/metrics` endpoint and extract counter values without needing a running Prometheus instance. Test: scrape `/metrics` from ingest, parse `ingest_events_total`, verify it is a valid float64.

---

## Tests

### Unit Tests
- `tests/fake-receiver/main_test.go`: test the fake receiver's gRPC behavior in each failure mode (success, fail_first_n, always_fail, delay) using an in-process gRPC client.
- `tests/fake-receiver/http_test.go`: test the HTTP inspection API (record events, query, filter by subscription_id, reset, config get/set).
- `tests/helpers/metrics_test.go`: test the Prometheus text format parser (scrapeMetric, assertMetricIncremented) against sample `/metrics` output.

### Integration Tests (docker-compose E2E)
- **Smoke test:** bring up E2E profile, create topic + subscription, publish event, verify fake receiver recorded it within 15s.
- **Retry + DLQ:** configure fake receiver to `fail_first_n=3`, set subscription `retry_max_attempts=2`, publish event, verify receiver recorded 2 attempts, verify DLQ metric incremented.
- **Filter test:** create subscription with filter `{"env": "prod"}`, publish matching and non-matching events, verify only matching event delivered to fake receiver.
- **Disable/enable test:** disable subscription, publish event, verify no delivery after 10s; re-enable, publish, verify delivery.
- **Delay test:** configure fake receiver with `delay_ms=2000`, publish event, verify delivery latency metric reflects the delay.
- **Metrics assertion test:** capture baseline metrics, perform operations, verify expected counter deltas using direct `/metrics` scrape.

### Failure Injection Tests
- **Kafka down:** stop Kafka container, attempt publish, verify 503; restart, verify recovery.
- **Delivery service restart:** kill delivery container, restart, verify events published during downtime are delivered (at-least-once via Kafka offset).
- **Fake receiver restart:** stop fake receiver, publish events (delivery retries), restart receiver, verify eventual delivery.

### Commands
```bash
# Bring up E2E environment
docker compose -f deployments/docker-compose.yml --profile e2e up -d

# Bring up E2E + observability
docker compose -f deployments/docker-compose.yml --profile e2e --profile observability up -d

# Run fake receiver unit tests
go test ./tests/fake-receiver/... -v -count=1

# Run E2E integration tests
go test ./tests/... -tags=e2e -v -count=1 -timeout=180s

# Tear down
docker compose -f deployments/docker-compose.yml --profile e2e down -v
```

---

## Benchmarks + "Success"

**N/A for test infrastructure.** The fake receiver and docker-compose setup are not on the critical data path. They exist purely to support testing. The relevant benchmarks are defined in the Ingest/Delivery plan (INGEST_DELIVERY.md) and run against the real services within the E2E environment.

The only performance-adjacent concern is that the fake receiver should not be a bottleneck during load tests. It should handle >= 10k events/s (trivial for a Go gRPC server that appends to an in-memory slice).

---

# Please produce (no code yet):

## 1) Recommended API Surface

**Fake gRPC Receiver (2 ports):**

| # | Protocol | Port | Path/Method | Behavior |
|---|----------|------|-------------|----------|
| 1 | gRPC | 50051 | `target.v1.EventReceiver/ReceiveEvent` | Accept/fail deliveries per failure config |
| 2 | HTTP | 50052 | `GET /events` | List recorded events (optional `?subscription_id=` filter) |
| 3 | HTTP | 50052 | `GET /events/count` | Count of recorded events |
| 4 | HTTP | 50052 | `DELETE /events` | Reset all state (events + failure counters) |
| 5 | HTTP | 50052 | `GET /config` | Get current failure configuration |
| 6 | HTTP | 50052 | `PUT /config` | Set failure configuration |
| 7 | HTTP | 50052 | `GET /healthz` | Health check |
| 8 | HTTP | 50052 | `GET /metrics` | Prometheus metrics |

**Metrics Assertion Helper (Go library, not a service):**

| # | Function | Behavior |
|---|----------|----------|
| 1 | `ScrapeMetric(url, name, labels) float64` | Fetch `/metrics`, parse, return value |
| 2 | `CaptureBaseline(url, metrics) map` | Snapshot current values for a list of metrics |
| 3 | `AssertMetricDelta(t, url, name, labels, baseline, expectedDelta)` | Assert counter changed by expected amount |

## 2) Folder Structure

```
pubsub-router/
|-- deployments/
|   |-- docker-compose.yml          # All services, profiles: e2e, observability
|   |-- prometheus.yml               # Prometheus scrape config
|   |-- grafana/
|   |   |-- datasources/
|   |   |   |-- prometheus.yml       # Grafana datasource provisioning
|   |   |-- dashboards/
|   |       |-- dashboard.yml        # Dashboard provisioning config
|   |       |-- pubsub-overview.json # Pre-built Grafana dashboard
|-- tests/
|   |-- fake-receiver/
|   |   |-- main.go                  # Fake receiver entrypoint (gRPC + HTTP servers)
|   |   |-- receiver.go              # gRPC handler + event store + failure config
|   |   |-- receiver_test.go         # Unit tests for gRPC behavior
|   |   |-- http.go                  # HTTP inspection API handlers
|   |   |-- http_test.go             # Unit tests for HTTP API
|   |   |-- Dockerfile               # Container image for fake receiver
|   |-- helpers/
|   |   |-- metrics.go               # Prometheus scrape + assertion helpers
|   |   |-- metrics_test.go          # Unit tests for metrics helpers
|   |   |-- client.go                # HTTP client helpers for admin/ingest APIs
|   |-- e2e/
|   |   |-- e2e_test.go              # E2E integration tests (build tag: e2e)
|   |-- testdata/
|       |-- event.json               # Sample event payload
|-- Dockerfile                       # Multi-stage Dockerfile for Go services (admin, ingest, delivery)
```

## 3) Step-by-step Task Plan

See "Tighten the plan into 4-9 small tasks" below.

## 4) Benchmark Plan

N/A for test infrastructure. See Benchmarks section above.

---

# Tighten the plan into 4-9 small tasks (STRICT)

### Task 1: docker-compose E2E Profile + Healthchecks
- **Outcome:** `deployments/docker-compose.yml` with all services under the `e2e` profile: Kafka (KRaft), admin, ingest, delivery, fake-receiver (placeholder image for now). Each service has a healthcheck. `depends_on: service_healthy` wires up the startup order. A multi-stage `Dockerfile` at the project root builds all three Go services. Prometheus + Grafana under the `observability` profile. `prometheus.yml` scrape config for all services.
- **Files to create/modify:** `deployments/docker-compose.yml`, `deployments/prometheus.yml`, `deployments/grafana/datasources/prometheus.yml`, `deployments/grafana/dashboards/dashboard.yml`, `Dockerfile`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml config --profiles e2e
  # Validate YAML syntax and profile assignment
  docker compose -f deployments/docker-compose.yml config --profiles observability
  ```
- **Commit message:** `feat(infra): docker-compose e2e and observability profiles with healthchecks`

### Task 2: Fake gRPC Receiver -- Core (gRPC Server + Event Store)
- **Outcome:** Fake receiver Go binary with a gRPC server on :50051 implementing `target.v1.EventReceiver/ReceiveEvent`. Records every incoming event in an in-memory store. Default behavior: always `ack=true`. Unit tests verify recording and default ack behavior.
- **Files to create/modify:** `tests/fake-receiver/main.go`, `tests/fake-receiver/receiver.go`, `tests/fake-receiver/receiver_test.go`, `tests/fake-receiver/go.mod` (or use project-level go.mod)
- **Verification:**
  ```bash
  go test ./tests/fake-receiver/... -run TestReceiver -v -count=1
  go build ./tests/fake-receiver/...
  ```
- **Commit message:** `feat(test): fake gRPC receiver with event recording`

### Task 3: Fake gRPC Receiver -- Failure Modes + HTTP Inspection API
- **Outcome:** Failure configuration support (`fail_first_n`, `always_fail`, `delay`) applied in the gRPC handler. HTTP server on :50052 with inspection endpoints: `GET /events`, `GET /events/count`, `DELETE /events` (reset), `GET /config`, `PUT /config`, `GET /healthz`, `GET /metrics`. Unit tests for each failure mode and each HTTP endpoint. Dockerfile for the fake receiver.
- **Files to create/modify:** `tests/fake-receiver/receiver.go` (add failure modes), `tests/fake-receiver/http.go`, `tests/fake-receiver/http_test.go`, `tests/fake-receiver/Dockerfile`
- **Verification:**
  ```bash
  go test ./tests/fake-receiver/... -v -count=1
  docker build -t fake-receiver -f tests/fake-receiver/Dockerfile .
  ```
- **Commit message:** `feat(test): fake receiver failure modes and HTTP inspection API`

### Task 4: Metrics Assertion Helpers
- **Outcome:** Go helper library for E2E tests: `ScrapeMetric` fetches and parses Prometheus text exposition format from a service URL, `CaptureBaseline` snapshots multiple metrics, `AssertMetricDelta` compares current values against baseline. Unit tests with sample Prometheus output.
- **Files to create/modify:** `tests/helpers/metrics.go`, `tests/helpers/metrics_test.go`
- **Verification:**
  ```bash
  go test ./tests/helpers/... -v -count=1
  ```
- **Commit message:** `feat(test): Prometheus metrics scrape and assertion helpers`

### Task 5: E2E Test Client Helpers
- **Outcome:** Go helper library with HTTP client functions for driving E2E tests: create/delete topics, create/delete subscriptions, publish events, query fake receiver events, set fake receiver failure config, reset fake receiver. Handles retries and timeouts for polling (e.g., wait for event delivery with exponential backoff).
- **Files to create/modify:** `tests/helpers/client.go`, `tests/helpers/client_test.go`
- **Verification:**
  ```bash
  go test ./tests/helpers/... -v -count=1
  ```
- **Commit message:** `feat(test): E2E test client helpers for admin, ingest, and fake receiver`

### Task 6: E2E Integration Test Suite
- **Outcome:** E2E test file (`build tag: e2e`) covering: smoke test (publish-to-delivery), retry + DLQ test, filter test, disable/enable subscription test, metrics assertion test. Each test resets fake receiver state before running. Tests use helpers from tasks 4-5.
- **Files to create/modify:** `tests/e2e/e2e_test.go`, `tests/testdata/event.json`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile e2e up -d
  go test ./tests/... -tags=e2e -v -count=1 -timeout=180s
  docker compose -f deployments/docker-compose.yml --profile e2e down -v
  ```
- **Commit message:** `test(e2e): integration test suite with metrics assertions`

### Task 7: Grafana Dashboard + Observability Profile Smoke Test
- **Outcome:** Pre-provisioned Grafana dashboard JSON for the pubsub-router (ingest rate, delivery latency, retry count, DLQ depth panels). Grafana datasource provisioning YAML. Verify the observability profile starts cleanly and Grafana loads the dashboard.
- **Files to create/modify:** `deployments/grafana/datasources/prometheus.yml`, `deployments/grafana/dashboards/dashboard.yml`, `deployments/grafana/dashboards/pubsub-overview.json`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile e2e --profile observability up -d
  curl -sf http://localhost:9090/api/v1/targets | jq '.data.activeTargets | length'
  curl -sf http://localhost:3000/api/health
  docker compose -f deployments/docker-compose.yml --profile e2e --profile observability down -v
  ```
- **Commit message:** `feat(infra): Grafana dashboard and observability profile`

---

### Top 3 Risks/Unknowns

**Risk 1: Bitnami Kafka KRaft mode healthcheck reliability -- the container may report healthy before the broker is truly ready to accept topic creation.**
- Validation: Start the Kafka container, run the healthcheck command (`kafka-topics.sh --list`), then immediately attempt to create a topic via `franz-go` admin client. If topic creation fails intermittently, add a more robust readiness check (e.g., attempt to list topics + verify metadata is available) or increase the healthcheck start period.
- Time: ~10 minutes.

**Risk 2: docker-compose `depends_on: service_healthy` combined with build context paths -- the Go services may not build correctly from the multi-stage Dockerfile if the build context doesn't include all required source files.**
- Validation: Write the Dockerfile, set the build context to the project root, verify `docker compose build` succeeds for all services. Check that `go.mod`/`go.sum` and all `internal/` packages are included in the build context.
- Time: ~10 minutes.

**Risk 3: Fake receiver gRPC + HTTP on two ports in one container -- port mapping and service discovery must work correctly in the docker-compose network for both the delivery service (gRPC :50051) and the test runner (HTTP :50052).**
- Validation: Run the fake receiver locally, verify gRPC and HTTP on separate ports work. In docker-compose, verify `delivery` can reach `fake-receiver:50051` (gRPC) and the host test runner can reach `localhost:50052` (HTTP). If host networking causes issues, consider exposing both ports explicitly.
- Time: ~5 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Test Infra

### Coding Style
- Fake receiver code lives in `tests/fake-receiver/`. Single `main.go` entrypoint, `receiver.go` for gRPC logic, `http.go` for inspection API.
- Test helpers live in `tests/helpers/`. Reusable across all E2E tests.
- Use `testing.T` helpers (`t.Helper()`, `t.Cleanup()`) in all test helper functions.
- Integration tests use build tag `//go:build e2e`. Never mix unit and integration tests in the same file.
- Fake receiver uses `sync.RWMutex` for shared state. No channels for event recording (simplicity over concurrency elegance).

### Dev Commands
```bash
# Bring up E2E environment
docker compose -f deployments/docker-compose.yml --profile e2e up -d

# Bring up E2E + observability
docker compose -f deployments/docker-compose.yml --profile e2e --profile observability up -d

# Run E2E tests
go test ./tests/... -tags=e2e -v -count=1 -timeout=180s

# Run fake receiver unit tests
go test ./tests/fake-receiver/... -v -count=1

# Tear down
docker compose -f deployments/docker-compose.yml --profile e2e down -v

# Rebuild containers after code changes
docker compose -f deployments/docker-compose.yml --profile e2e build
```

### Before You Commit Checklist
- [ ] `go test ./tests/fake-receiver/... -v` passes
- [ ] `go test ./tests/helpers/... -v` passes
- [ ] `docker compose config` validates without errors
- [ ] If you changed docker-compose.yml, verify `--profile e2e up -d` starts cleanly
- [ ] If you changed the fake receiver, rebuild the container image
- [ ] Integration tests pass: `go test ./tests/... -tags=e2e -v -timeout=180s`

### Guardrails
- Never use `network_mode: host` in docker-compose -- use the default bridge network for service discovery.
- Fake receiver must always record events before applying failure logic (tests depend on seeing failed attempts).
- Always reset fake receiver state between test cases (`DELETE /events`).
- Integration test timeout should be >= 180s to account for container startup + Kafka rebalancing.
- Do not hardcode service URLs in tests -- use constants or environment variables so they work both locally and in CI.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Test Infra

### Flow / Architecture
- E2E tests run against a full docker-compose environment: Kafka, Admin, Ingest, Delivery, and a Fake gRPC Receiver.
- The Fake Receiver replaces real subscriber services: it implements the same `EventReceiver/ReceiveEvent` gRPC contract but records events and supports configurable failure modes.
- Tests drive the system via HTTP (Admin API, Ingest API, Fake Receiver inspection API) and assert on both delivered events and Prometheus metrics.
- Two docker-compose profiles: `e2e` (core services + fake receiver) and `observability` (adds Prometheus + Grafana).

### Key Engineering Decisions + Tradeoffs
- Direct `/metrics` scrape over Prometheus queries for assertions: simpler, no Prometheus dependency for basic tests, but cannot do rate-based or windowed assertions. Prometheus queries available as a secondary option when the observability profile is active.
- Fake receiver records events even on failure: enables retry behavior verification at the cost of slightly more complex event store logic.
- Single fake receiver instance (not per-subscription): simpler docker-compose config, uses `subscription_id` field to distinguish events. Trade-off: cannot simulate per-subscription target behavior differences (acceptable for MVP).
- HTTP inspection API on a separate port (50052) from gRPC (50051): clean separation, avoids gRPC-web complexity, straightforward for Go test HTTP clients.

### Limits of MVP + Next Steps
- No per-subscription fake receivers (all subscriptions point to the same receiver instance).
- No TLS on the fake receiver gRPC port.
- No CI integration (manual `docker compose up` + `go test`; add GitHub Actions workflow in v2).
- No test data seeding tool (tests create topics/subscriptions inline; could add a seed script for complex scenarios).
- Grafana dashboards are basic (single overview); add per-service dashboards in v2.

### How to Run Locally + How to Validate
- `docker compose -f deployments/docker-compose.yml --profile e2e up -d` starts all E2E services.
- Wait for all healthchecks: `docker compose ps` should show all services as "healthy".
- Run tests: `go test ./tests/... -tags=e2e -v -timeout=180s`.
- To inspect the fake receiver: `curl http://localhost:50052/events`.
- To add observability: `docker compose --profile e2e --profile observability up -d`, then open Grafana at `http://localhost:3000`.
- Tear down: `docker compose --profile e2e down -v`.

---

## READY FOR APPROVAL

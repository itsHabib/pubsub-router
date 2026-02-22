# /docs/perf/TELEMETRY_PLAN.md -- Performance Telemetry & Observability Plan

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **performance telemetry and observability layer** in which we **instrument, profile, and dashboard every latency-contributing stage of the pub/sub pipeline so that perf test runs produce actionable data about throughput, latency, retries, backlog, and Go runtime overhead**.

### Role + Scope (fill in)
- **Role:** Perf Telemetry / Observability Engineer
- **Scope:** Performance-focused metrics, histogram tuning, Grafana dashboards for perf runs, Go runtime telemetry, pprof profiling hooks, load-test correlation. I do NOT own application business logic, Kafka topic management, admin API, delivery retry logic implementation, or docker-compose infrastructure (only observability additions to it).
- **File you will write:** `/docs/perf/TELEMETRY_PLAN.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** All three services (admin :8080, ingest :8081, delivery :8082) expose performance-critical Prometheus metrics with correctly tuned histogram buckets.
- **FR2:** A "Perf Run Overview" Grafana dashboard answers: what is the current throughput? where is latency introduced? are retries/DLQ spiking? is backlog growing or draining?
- **FR3:** A "Deep Dive" Grafana dashboard answers: is Go runtime (GC, goroutines, memory) a bottleneck? what do per-stage latency breakdowns look like? how do payload sizes distribute?
- **FR4:** pprof HTTP endpoints are available on all services during perf runs for CPU, heap, goroutine, and block profiling.
- **FR5:** Each perf run is tagged with a `run_id` label or annotation so that dashboard results from different runs can be isolated and compared.
- **FR6:** Observability overhead is measured and kept below 5% of baseline throughput.
- **Tests required:** verification commands to confirm metrics endpoints emit expected metric names, dashboards load without error, and pprof endpoints respond.
- **Metrics required:** see full inventory in "Data Model" section.

## Non-Functional Requirements
- Language/runtime: Go 1.22+ (matches existing services).
- Local dev: `docker compose --profile e2e --profile observability up -d` brings up everything including Prometheus + Grafana with perf dashboards.
- Observability: `/metrics` + `/debug/pprof/` on every service; pre-provisioned Grafana dashboards.
- Safety: pprof endpoints are opt-in (enabled via `PPROF_ENABLED=true` env var) so they are not accidentally exposed in production.
- Performance: metric instrumentation itself must not introduce measurable latency (no high-cardinality label explosions).

---

## Assumptions / System Model
- **Deployment environment:** local docker-compose for all perf testing. Prometheus scrape interval 5s (existing). Grafana with provisioned dashboards.
- **Failure modes:** Prometheus OOM if cardinality is too high; Grafana dashboard slow with too many series; pprof capture stalling service if taken during saturation.
- **Existing metrics baseline:** Ingest has 3 metrics (`ingest_events_total`, `ingest_latency_seconds`, `ingest_errors_total`). Delivery has 6 metrics (`delivery_success_total`, `delivery_retries_total`, `delivery_dlq_total`, `delivery_filtered_total`, `delivery_latency_seconds`, `delivery_consumer_lag`). Go collector and process collector are already registered. One overview dashboard exists with 10 panels.
- **High-cardinality risk:** `subscription_id` labels on delivery metrics are acceptable (bounded by number of subscriptions, typically < 100). `topic` labels on ingest are bounded (admin-managed). No unbounded labels (event ID, source, type) should ever appear on metrics.

---

## Data Model (as relevant to your role)

### Complete Performance Metric Inventory

#### Ingest Metrics (existing -- tuning needed)

| Metric | Type | Labels | Current State | Perf Change |
|--------|------|--------|---------------|-------------|
| `ingest_events_total` | Counter | `topic`, `status` | Exists | None -- keep as-is |
| `ingest_latency_seconds` | Histogram | `topic` | Exists, `DefBuckets` | **Re-bucket**: `[0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5]` to give sub-10ms resolution for the 20ms p95 target |
| `ingest_errors_total` | Counter | `topic`, `error_type` | Exists | None -- keep as-is |

#### Ingest Metrics (new)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `ingest_payload_bytes` | Histogram | `topic` | Payload size distribution; buckets: `[256, 1024, 4096, 16384, 65536, 262144, 1048576]` |
| `ingest_kafka_produce_seconds` | Histogram | `topic` | Kafka produce latency only (excludes validation); same buckets as `ingest_latency_seconds`. Reveals whether latency is in validation or Kafka. |
| `ingest_inflight_requests` | Gauge | (none) | Current number of in-flight publish requests; detects backpressure |

#### Delivery Metrics (existing -- tuning needed)

| Metric | Type | Labels | Current State | Perf Change |
|--------|------|--------|---------------|-------------|
| `delivery_success_total` | Counter | `subscription_id` | Exists | None |
| `delivery_retries_total` | Counter | `subscription_id` | Exists | None |
| `delivery_dlq_total` | Counter | `subscription_id` | Exists | None |
| `delivery_filtered_total` | Counter | `subscription_id` | Exists | None |
| `delivery_latency_seconds` | Histogram | `subscription_id`, `outcome` | Exists, `DefBuckets` | **Re-bucket**: `[0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0]` to give resolution at sub-50ms target |
| `delivery_consumer_lag` | Gauge | `subscription_id` | Exists | None |

#### Delivery Metrics (new)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `delivery_grpc_call_seconds` | Histogram | `subscription_id`, `status` | gRPC call latency only (excludes deserialization, filter). `status` = `ok`, `nack`, `error`. Buckets: `[0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 5.0]` |
| `delivery_batch_size` | Histogram | `subscription_id` | Records fetched per `PollFetches` call; reveals Kafka fetch efficiency. Buckets: `[1, 5, 10, 25, 50, 100, 250, 500]` |
| `delivery_retry_backoff_seconds` | Histogram | `subscription_id` | Actual backoff sleep duration per retry; detects backoff config impact. Buckets: `[0.1, 0.5, 1.0, 2.0, 5.0, 10.0, 30.0]` |

#### Go Runtime Metrics (already registered via `collectors.NewGoCollector()`)

These are already exposed by the existing `GoCollector`. No code changes needed. Key metrics for perf analysis:

| Metric | What It Tells Us |
|--------|-----------------|
| `go_goroutines` | Active goroutine count; correlate with subscription count |
| `go_gc_duration_seconds` | GC pause duration; check p99 under load |
| `go_memstats_alloc_bytes` | Current heap allocation; watch for leaks |
| `go_memstats_heap_inuse_bytes` | Heap in use; memory pressure indicator |
| `go_memstats_sys_bytes` | Total memory obtained from OS |
| `go_memstats_mallocs_total` | Allocation rate; high rates indicate GC pressure |
| `process_resident_memory_bytes` | RSS; must stay < 256 MB per service |

### Label Cardinality Rules (MUST follow)

1. **Never** use event-level fields as labels: no `event_id`, `event_type`, `event_source`, `subject`.
2. `topic` label: bounded by admin-created topics. Safe.
3. `subscription_id` label: bounded by admin-created subscriptions. Safe.
4. `status`/`outcome`/`error_type` labels: bounded enumeration (3-5 values). Safe.
5. **No label should exceed 100 unique values.** If it does, aggregate or remove it.

### Histogram Bucket Design Rationale

**Ingest latency** target is p95 < 20ms. Default Prometheus buckets (`[0.005, 0.01, 0.025, 0.05, ...]`) have only one bucket below 10ms. We need finer sub-10ms resolution to distinguish 2ms vs 8ms p95 during optimization.

**Delivery latency** target is p95 < 50ms (excluding target). Default buckets lack resolution in the 5-50ms range. Custom buckets give 4 observation points in that range.

**Payload sizes** use power-of-4 buckets from 256B to 1MB to match the 1MB payload cap and reveal size distribution patterns.

---

## APIs (as relevant to your role)

### Metrics Endpoints (existing -- no change)
| Service | Endpoint | Notes |
|---------|----------|-------|
| Admin | `GET :8080/metrics` | Admin CRUD metrics + Go runtime |
| Ingest | `GET :8081/metrics` | Ingest pipeline metrics + Go runtime |
| Delivery | `GET :8082/metrics` | Delivery pipeline metrics + Go runtime |

### pprof Endpoints (new -- gated by `PPROF_ENABLED=true`)

Each service registers `net/http/pprof` handlers when `PPROF_ENABLED=true`:

| Endpoint | Purpose |
|----------|---------|
| `GET /debug/pprof/profile?seconds=30` | 30-second CPU profile |
| `GET /debug/pprof/heap` | Heap allocation snapshot |
| `GET /debug/pprof/goroutine?debug=2` | Full goroutine dump with stacks |
| `GET /debug/pprof/block` | Block profile (mutex contention) |
| `GET /debug/pprof/allocs` | Past allocation sites |

These endpoints are served on the same port as `/metrics` (8080/8081/8082). They are not registered unless `PPROF_ENABLED=true`.

### Perf Run Tagging (new convention)

Each perf/load test run sets a Prometheus external label or uses Grafana annotation:

- **Approach A (recommended):** Grafana annotation API. At run start, `POST /api/annotations` with `{"text": "perf-run: <run_id>", "tags": ["perf-run"]}`. At run end, close the annotation. Dashboard time range filters isolate the run.
- **Approach B (fallback):** Prometheus recording rule with `run_id` label injected by the load test harness as a metric label on a synthetic gauge `perf_run_info{run_id="...", scenario="..."}`.

Recommended: **Approach A** because it does not inflate Prometheus cardinality and Grafana annotations are built-in.

---

## Architecture / Component Boundaries (as relevant)

### What This Plan Touches

```
+-----------+     +-----------+     +-----------+
|  Admin    |     |  Ingest   |     |  Delivery |
|  :8080    |     |  :8081    |     |  :8082    |
+-----------+     +-----------+     +-----------+
  |/metrics|       |/metrics|       |/metrics|
  |/debug/ |       |/debug/ |       |/debug/ |
  |pprof   |       |pprof   |       |pprof   |
  +---+----+       +---+----+       +---+----+
      |                |                |
      v                v                v
  +---------------------------------------+
  |          Prometheus :9090             |
  |  (scrape 5s; retention 15d)          |
  +-------------------+-------------------+
                      |
                      v
  +---------------------------------------+
  |          Grafana :3000                |
  |  +-------------------------------+   |
  |  | Perf Run Overview (must-have) |   |
  |  +-------------------------------+   |
  |  | Deep Dive (GC/pprof/payload)  |   |
  |  +-------------------------------+   |
  +---------------------------------------+
```

### Components Modified

| Component | Change |
|-----------|--------|
| `internal/ingest/handler.go` | Add `ingest_kafka_produce_seconds`, `ingest_payload_bytes`, `ingest_inflight_requests`. Re-bucket `ingest_latency_seconds`. |
| `internal/delivery/metrics.go` | Add `delivery_grpc_call_seconds`, `delivery_batch_size`, `delivery_retry_backoff_seconds`. Re-bucket `delivery_latency_seconds`. |
| `cmd/*/main.go` (all 3 services) | Conditionally register `net/http/pprof` when `PPROF_ENABLED=true`. |
| `deployments/docker-compose.yml` | Add `PPROF_ENABLED=true` env var to all services in e2e profile. |
| `deployments/prometheus.yml` | No change needed (already scrapes all 3 services at 5s). |
| `deployments/grafana/dashboards/` | Add `pubsub-perf-overview.json` and `pubsub-perf-deepdive.json`. |

### Concurrency / Overhead Considerations

- Prometheus `client_golang` metric operations (counter Inc, histogram Observe) are lock-free atomic operations. Overhead: < 100ns per observation.
- pprof CPU profiling adds ~5% overhead only while actively sampling. It is not always-on -- triggered manually via HTTP endpoint.
- pprof heap profiling has ~0% overhead (sampling based, always-on in Go runtime).
- The new metrics add 6 time series per subscription (3 new histograms). With 10 subscriptions, that is ~60 additional series -- negligible for Prometheus.

---

## Correctness Invariants (must be explicit)

1. **No high-cardinality labels.** Every metric label must have bounded cardinality (< 100 unique values). Violation would cause Prometheus OOM and skew perf test results. Test: after a load test, `curl /metrics | wc -l` should be < 5000 lines per service.

2. **Histogram buckets cover the target SLO range.** `ingest_latency_seconds` must have at least 3 buckets below the 20ms target. `delivery_latency_seconds` must have at least 3 buckets below the 50ms target. Test: `curl /metrics | grep _bucket` and verify bucket boundaries.

3. **pprof does not run unless opted in.** With `PPROF_ENABLED` unset or `false`, `GET /debug/pprof/profile` must return 404. Test: start service without env var, verify 404.

4. **Metric instrumentation does not alter business logic.** Adding `Observe()` / `Inc()` calls must not change control flow, error handling, or return values. Test: existing unit tests must pass unchanged.

5. **Dashboard queries match actual metric names.** Every PromQL expression in dashboard JSON must reference a metric name that exists in the codebase. Test: for each panel, verify the metric name appears in `grep -r` of the Go source.

6. **Perf run annotations do not pollute non-perf dashboards.** Annotations are tagged with `perf-run` and only displayed on perf dashboards. Test: open the existing "PubSub Router Overview" dashboard, verify no perf annotations appear.

---

## Tests

### Verification Commands (not unit tests -- these verify telemetry plumbing)

**Metric endpoint smoke tests:**
```bash
# Verify ingest metrics exist with correct names
curl -s http://localhost:8081/metrics | grep -c 'ingest_latency_seconds_bucket'
# Expected: >= 11 lines (one per bucket + +Inf)

curl -s http://localhost:8081/metrics | grep -c 'ingest_kafka_produce_seconds_bucket'
# Expected: >= 11 lines

curl -s http://localhost:8081/metrics | grep 'ingest_payload_bytes_bucket'
# Expected: bucket boundaries include 256, 1024, 4096, ...

curl -s http://localhost:8081/metrics | grep 'ingest_inflight_requests'
# Expected: 1 line (gauge)

# Verify delivery metrics
curl -s http://localhost:8082/metrics | grep -c 'delivery_grpc_call_seconds_bucket'
# Expected: >= 10 lines

curl -s http://localhost:8082/metrics | grep 'delivery_batch_size_bucket'
# Expected: bucket boundaries include 1, 5, 10, 25, ...

# Verify Go runtime metrics
curl -s http://localhost:8081/metrics | grep 'go_goroutines'
# Expected: 1 line with current goroutine count

curl -s http://localhost:8082/metrics | grep 'go_gc_duration_seconds'
# Expected: quantile lines
```

**pprof endpoint tests:**
```bash
# With PPROF_ENABLED=true
curl -s -o /dev/null -w '%{http_code}' http://localhost:8081/debug/pprof/heap
# Expected: 200

curl -s -o /dev/null -w '%{http_code}' http://localhost:8081/debug/pprof/goroutine?debug=2
# Expected: 200

# CPU profile (1-second sample for quick test)
curl -s -o /dev/null -w '%{http_code}' 'http://localhost:8081/debug/pprof/profile?seconds=1'
# Expected: 200

# Without PPROF_ENABLED
PPROF_ENABLED=false ./ingest &
curl -s -o /dev/null -w '%{http_code}' http://localhost:8081/debug/pprof/heap
# Expected: 404
```

**Dashboard verification:**
```bash
# Verify dashboards are provisioned in Grafana
curl -s http://admin:admin@localhost:3000/api/search?query=perf | jq '.[].title'
# Expected: "PubSub Perf Run Overview", "PubSub Perf Deep Dive"

# Verify no dashboard errors (all panels resolve)
curl -s http://admin:admin@localhost:3000/api/dashboards/uid/pubsub-perf-overview | jq '.meta.provisioned'
# Expected: true
```

**Cardinality check:**
```bash
# After a load test run, verify total series count is reasonable
curl -s http://localhost:9090/api/v1/label/__name__/values | jq '.data | length'
# Expected: < 200 unique metric names

# Check per-service metric line count
curl -s http://localhost:8081/metrics | wc -l
# Expected: < 3000

curl -s http://localhost:8082/metrics | wc -l
# Expected: < 5000
```

### Commands
```bash
# Run existing unit tests to verify no regression from instrumentation changes
go test ./internal/ingest/... -v -count=1
go test ./internal/delivery/... -v -count=1

# Run with race detector
go test ./internal/ingest/... ./internal/delivery/... -race -count=1

# Full integration (with observability profile)
docker compose -f deployments/docker-compose.yml --profile e2e --profile observability up -d
# Then run verification commands above
```

---

## Benchmarks + "Success"

### Observability Overhead Benchmark

**What to measure:** throughput delta between "baseline" (no new metrics) and "instrumented" (all new metrics + pprof enabled).

**Target:** < 5% throughput reduction from added instrumentation.

**Method:**
1. Run ingest load test (10k events) without new metrics (old binary). Record throughput.
2. Run same load test with new metrics + pprof enabled. Record throughput.
3. Compare. Delta must be < 5%.

**Command:**
```bash
# Baseline
hey -n 100000 -c 50 -m POST -H "Content-Type: application/json" \
  -D tests/testdata/event.json \
  http://localhost:8081/v1/events?topic=bench-topic

# Instrumented (same command, new binary)
# Compare "Requests/sec" from both runs
```

### Dashboard Usefulness Validation

**Success criteria for Perf Run Overview dashboard:**
- During a 60-second load test, all 8 panels show non-zero data.
- The throughput panel shows the expected rate (within 20% of `hey` reported rate).
- Latency quantile panel shows p50, p95, p99 lines that match `hey` output within 10%.
- Consumer lag panel shows lag increasing during load, then draining after.

---

# Please produce (no code yet):

## 1) Recommended API Surface

**No new external APIs.** This plan adds:
- 6 new Prometheus metrics (3 ingest, 3 delivery) on existing `/metrics` endpoints.
- pprof endpoints on existing HTTP servers (conditional).
- 2 new Grafana dashboard JSON files (provisioned automatically).
- Grafana annotation convention for perf run tagging.

## 2) Folder Structure

```
pubsub-router/
|-- internal/
|   |-- ingest/
|   |   |-- handler.go              # Add 3 new metrics + re-bucket latency
|   |-- delivery/
|   |   |-- metrics.go              # Add 3 new metrics + re-bucket latency
|   |-- config/
|   |   |-- config.go               # Add PPROF_ENABLED env var
|-- cmd/
|   |-- admin/main.go               # Conditional pprof registration
|   |-- ingest/main.go              # Conditional pprof registration
|   |-- delivery/main.go            # Conditional pprof registration
|-- deployments/
|   |-- docker-compose.yml          # Add PPROF_ENABLED=true to service envs
|   |-- grafana/
|   |   |-- dashboards/
|   |   |   |-- pubsub-overview.json        # (existing, unchanged)
|   |   |   |-- pubsub-perf-overview.json   # NEW: Perf Run Overview
|   |   |   |-- pubsub-perf-deepdive.json   # NEW: Perf Deep Dive
```

## 3) Step-by-step Task Plan

See "Tighten the plan into 4-9 small tasks" below.

## 4) Benchmark Plan

See **Benchmarks + "Success"** section above. Success = < 5% overhead; dashboards show data during load tests.

---

# Tighten the plan into 4-9 small tasks (STRICT)

### Task 1: Re-bucket existing histograms + add ingest perf metrics
- **Outcome:** `ingest_latency_seconds` uses perf-tuned buckets. Three new metrics added: `ingest_kafka_produce_seconds`, `ingest_payload_bytes`, `ingest_inflight_requests`. Existing tests still pass.
- **Files to create/modify:** `internal/ingest/handler.go`
- **Verification:**
  ```bash
  go test ./internal/ingest/... -v -count=1
  go vet ./internal/ingest/...
  curl -s http://localhost:8081/metrics | grep ingest_kafka_produce_seconds_bucket
  curl -s http://localhost:8081/metrics | grep ingest_payload_bytes_bucket
  curl -s http://localhost:8081/metrics | grep ingest_inflight_requests
  ```
- **Commit message:** `perf(ingest): re-bucket latency histogram and add kafka produce / payload / inflight metrics`

### Task 2: Re-bucket delivery histogram + add delivery perf metrics
- **Outcome:** `delivery_latency_seconds` uses perf-tuned buckets. Three new metrics added: `delivery_grpc_call_seconds`, `delivery_batch_size`, `delivery_retry_backoff_seconds`. Existing tests still pass.
- **Files to create/modify:** `internal/delivery/metrics.go`, `internal/delivery/worker.go` (instrument gRPC call), `internal/delivery/consumer.go` (instrument batch size)
- **Verification:**
  ```bash
  go test ./internal/delivery/... -v -count=1
  go vet ./internal/delivery/...
  curl -s http://localhost:8082/metrics | grep delivery_grpc_call_seconds_bucket
  curl -s http://localhost:8082/metrics | grep delivery_batch_size_bucket
  curl -s http://localhost:8082/metrics | grep delivery_retry_backoff_seconds_bucket
  ```
- **Commit message:** `perf(delivery): re-bucket latency histogram and add grpc call / batch size / backoff metrics`

### Task 3: Conditional pprof registration on all services
- **Outcome:** When `PPROF_ENABLED=true`, all three services expose `/debug/pprof/*` endpoints. When unset or false, those routes return 404. Config env var added.
- **Files to create/modify:** `cmd/admin/main.go`, `cmd/ingest/main.go`, `cmd/delivery/main.go`, `internal/config/config.go`
- **Verification:**
  ```bash
  PPROF_ENABLED=true go run ./cmd/ingest/... &
  curl -s -o /dev/null -w '%{http_code}' http://localhost:8081/debug/pprof/heap  # expect 200
  kill %1
  go run ./cmd/ingest/... &
  curl -s -o /dev/null -w '%{http_code}' http://localhost:8081/debug/pprof/heap  # expect 404
  kill %1
  ```
- **Commit message:** `perf: add conditional pprof endpoint registration gated by PPROF_ENABLED`

### Task 4: Grafana "Perf Run Overview" dashboard (must-have)
- **Outcome:** A provisioned Grafana dashboard with 8 panels covering: ingest throughput, ingest latency quantiles (p50/p95/p99), delivery throughput, delivery latency quantiles, retry rate, DLQ rate, consumer lag, and error rate. Includes a `run_id` annotation query to mark perf test windows.
- **Files to create/modify:** `deployments/grafana/dashboards/pubsub-perf-overview.json`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile observability up -d
  curl -s http://admin:admin@localhost:3000/api/search?query=perf | jq '.[].title'
  # expect: "PubSub Perf Run Overview"
  ```
- **Commit message:** `perf(grafana): add Perf Run Overview dashboard with throughput, latency, errors, lag`

### Task 5: Grafana "Perf Deep Dive" dashboard
- **Outcome:** A provisioned Grafana dashboard with panels for: Go goroutine count, GC pause duration, heap usage, allocation rate, RSS memory, ingest Kafka produce latency vs total latency, delivery gRPC call latency breakdown, payload size distribution, batch size distribution, and retry backoff distribution.
- **Files to create/modify:** `deployments/grafana/dashboards/pubsub-perf-deepdive.json`
- **Verification:**
  ```bash
  curl -s http://admin:admin@localhost:3000/api/search?query=deep | jq '.[].title'
  # expect: "PubSub Perf Deep Dive"
  ```
- **Commit message:** `perf(grafana): add Perf Deep Dive dashboard with Go runtime, stage breakdown, sizing`

### Task 6: Docker-compose updates + perf run annotation script + overhead test
- **Outcome:** Docker-compose services have `PPROF_ENABLED=true` in e2e profile. A small shell script (`tests/perf/annotate-run.sh`) creates/closes Grafana annotations for perf runs. Overhead benchmark confirms < 5% throughput impact.
- **Files to create/modify:** `deployments/docker-compose.yml`, `tests/perf/annotate-run.sh`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile e2e --profile observability up -d
  curl -s -o /dev/null -w '%{http_code}' http://localhost:8081/debug/pprof/heap  # expect 200
  bash tests/perf/annotate-run.sh start test-1
  bash tests/perf/annotate-run.sh stop test-1
  curl -s http://admin:admin@localhost:3000/api/annotations | jq '.[0].text'
  # expect: "perf-run: test-1"
  ```
- **Commit message:** `perf: add pprof env to docker-compose, run annotation script, overhead validation`

---

### Top 3 Risks/Unknowns

**Risk 1: Re-bucketing histograms resets existing Prometheus data.**
- Impact: During a running perf test, changing histogram buckets and restarting a service resets the histogram. This is a one-time issue.
- Validation: Confirm that after restart, `curl /metrics | grep _bucket` shows the new bucket boundaries. Verify by running a quick 10-second load test and checking that histogram data populates. Time: ~5 minutes.

**Risk 2: pprof CPU profiling during a saturated load test causes throughput dip > 5%.**
- Impact: If CPU profiling itself consumes significant CPU, the perf test results become unreliable while profiling.
- Validation: Run a 60-second load test. At t=20s, trigger a 10-second CPU profile. Compare throughput during the profiled window vs the non-profiled window. If delta > 10%, document the caveat and recommend profiling only at lower loads or on a separate run. Time: ~10 minutes.

**Risk 3: Grafana annotation API requires authentication that differs across Grafana versions.**
- Impact: The annotation script may fail if Grafana auth is not set up as expected.
- Validation: Test `curl -X POST -H "Content-Type: application/json" -d '{"text":"test"}' http://admin:admin@localhost:3000/api/annotations` and verify 200 response. Grafana is configured with `GF_AUTH_ANONYMOUS_ENABLED=true` in docker-compose, but annotations may still require basic auth. Time: ~5 minutes.

---

# Grafana Dashboard Panel Specifications

## Dashboard 1: "PubSub Perf Run Overview" (must-have)

**Variables:**
- `$interval` = `1m` (auto-adjustable)

**Row 1: Throughput (y=0)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Ingest Throughput | timeseries | `sum(rate(ingest_events_total{status="success"}[$interval]))` | ops |
| Delivery Throughput | timeseries | `sum(rate(delivery_success_total[$interval]))` | ops |

**Row 2: Latency (y=8)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Ingest Latency | timeseries | `histogram_quantile(0.50, sum(rate(ingest_latency_seconds_bucket[$interval])) by (le))` (repeat for 0.95, 0.99) | seconds |
| Delivery Latency | timeseries | `histogram_quantile(0.50, sum(rate(delivery_latency_seconds_bucket[$interval])) by (le))` (repeat for 0.95, 0.99) | seconds |

**Row 3: Errors & Retries (y=16)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Retry Rate | timeseries | `sum(rate(delivery_retries_total[$interval])) by (subscription_id)` | ops |
| DLQ Rate | timeseries | `sum(rate(delivery_dlq_total[$interval])) by (subscription_id)` | ops |
| Ingest Error Rate | timeseries | `sum(rate(ingest_errors_total[$interval])) by (error_type)` | ops |
| Error Ratio | stat | `sum(rate(ingest_errors_total[$interval])) / sum(rate(ingest_events_total[$interval]))` | percent |

**Row 4: Backlog (y=24)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Consumer Lag | timeseries | `delivery_consumer_lag` by `subscription_id` | short |
| Lag Rate of Change | timeseries | `deriv(delivery_consumer_lag[5m])` by `subscription_id` (positive = growing, negative = draining) | short/s |

## Dashboard 2: "PubSub Perf Deep Dive"

**Variables:**
- `$interval` = `1m`
- `$service` = `ingest` / `delivery` / `admin` (dropdown)

**Row 1: Go Runtime (y=0)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Goroutine Count | timeseries | `go_goroutines{job="$service"}` | short |
| GC Pause Duration | timeseries | `go_gc_duration_seconds{job="$service", quantile="1"}` (worst-case) | seconds |
| Heap Usage | timeseries | `go_memstats_heap_inuse_bytes{job="$service"}` | bytes |
| RSS Memory | timeseries | `process_resident_memory_bytes{job="$service"}` | bytes |

**Row 2: Allocation Pressure (y=8)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Allocation Rate | timeseries | `rate(go_memstats_mallocs_total{job="$service"}[$interval])` | ops |
| GC Cycles | timeseries | `rate(go_gc_duration_seconds_count{job="$service"}[$interval])` | ops |

**Row 3: Stage Breakdown (y=16)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Ingest: Kafka Produce vs Total | timeseries | `histogram_quantile(0.95, rate(ingest_kafka_produce_seconds_bucket[$interval]))` overlaid with `histogram_quantile(0.95, rate(ingest_latency_seconds_bucket[$interval]))` | seconds |
| Delivery: gRPC Call vs Total | timeseries | `histogram_quantile(0.95, rate(delivery_grpc_call_seconds_bucket[$interval]))` overlaid with `histogram_quantile(0.95, rate(delivery_latency_seconds_bucket[$interval]))` | seconds |

**Row 4: Distributions (y=24)**

| Panel | Type | PromQL | Unit |
|-------|------|--------|------|
| Payload Size Dist. | heatmap or histogram | `sum(rate(ingest_payload_bytes_bucket[$interval])) by (le)` | bytes |
| Batch Size Dist. | heatmap or histogram | `sum(rate(delivery_batch_size_bucket[$interval])) by (le)` | short |
| Retry Backoff Dist. | heatmap or histogram | `sum(rate(delivery_retry_backoff_seconds_bucket[$interval])) by (le)` | seconds |

---

# pprof Usage Guide (for perf runs)

### When to Capture Profiles

| Scenario | Profile Type | Command |
|----------|-------------|---------|
| "Ingest throughput plateaued" | CPU (30s) | `curl -o cpu.prof 'http://localhost:8081/debug/pprof/profile?seconds=30'` |
| "Memory growing under load" | Heap | `curl -o heap.prof http://localhost:8081/debug/pprof/heap` |
| "Goroutine count unexpectedly high" | Goroutine | `curl -o goroutine.txt 'http://localhost:8082/debug/pprof/goroutine?debug=2'` |
| "Delivery throughput lower than expected" | CPU (30s) | `curl -o cpu.prof 'http://localhost:8082/debug/pprof/profile?seconds=30'` |
| "Suspected mutex contention" | Block | `curl -o block.prof http://localhost:8082/debug/pprof/block` |

### How to Analyze

```bash
# Interactive analysis
go tool pprof -http=:6060 cpu.prof

# Top functions by CPU time
go tool pprof -top cpu.prof

# Flame graph (requires pprof web UI)
go tool pprof -http=:6060 heap.prof
# Navigate to "Flame Graph" view in browser

# Compare two heap profiles (before/after)
go tool pprof -diff_base=heap-before.prof heap-after.prof
```

### Best Practices
- Capture CPU profiles during steady-state load, not during ramp-up or ramp-down.
- Take heap profiles at least 10 seconds apart for meaningful diff.
- Block profiles require `runtime.SetBlockProfileRate(1)` -- this will be set when `PPROF_ENABLED=true`.
- Do not capture CPU profiles while also running `go test -bench` in the same process -- interference.

---

# How to Avoid Observability Overhead Skewing Perf Tests

1. **Prometheus scrape interval is 5s.** Each scrape reads all metrics atomically. At ~200 time series per service, each scrape transfers ~20 KB. Negligible network and CPU impact.

2. **Metric operations are O(1) lock-free atomics.** `prometheus.Counter.Inc()` and `prometheus.Histogram.Observe()` use atomic compare-and-swap internally. Measured overhead: < 100ns per call. At 10k events/s, that is < 1ms total per second across all metrics.

3. **No logging in the hot path for metrics.** Metrics increment silently. `slog` calls for errors/warnings only -- not per-event.

4. **pprof CPU profiling is opt-in and short-duration.** A 30-second CPU profile samples at 100 Hz (default), adding ~5% overhead during the sample window only. Recommend: run profiling on a separate perf run, not the throughput measurement run.

5. **Histogram bucket count is bounded.** Each histogram has 10-12 buckets (not 50). More buckets = more `_bucket` time series = more Prometheus memory. Our 10-12 bucket design balances resolution with overhead.

6. **No derived metrics in the hot path.** PromQL computations (quantiles, rates) happen in Prometheus/Grafana, not in the Go services.

---

# Comparing Perf Runs

### Method: Grafana Annotations + Time Range Isolation

1. **Before load test:** `bash tests/perf/annotate-run.sh start <run_id> <scenario>`
   - Creates a Grafana annotation marking the run start.
2. **Run load test.**
3. **After load test:** `bash tests/perf/annotate-run.sh stop <run_id>`
   - Closes the annotation.
4. **In Grafana:** select the time range covering the annotation. The perf dashboards show data only for that window.
5. **To compare runs:** open two browser tabs, each with a different time range. Or use Grafana's "compare" feature by overlaying two time ranges.

### Naming Convention
- `run_id` format: `<date>-<scenario>-<sequence>`, e.g., `20260221-ingest-10k-001`
- `scenario` values: `ingest-throughput`, `delivery-throughput`, `retry-storm`, `backlog-drain`, `memory-soak`

### What to Compare Between Runs
| Metric | Query | Compare |
|--------|-------|---------|
| Ingest throughput | `sum(rate(ingest_events_total{status="success"}[1m]))` | Higher = better |
| Ingest p95 | `histogram_quantile(0.95, sum(rate(ingest_latency_seconds_bucket[1m])) by (le))` | Lower = better |
| Delivery p95 | `histogram_quantile(0.95, sum(rate(delivery_latency_seconds_bucket[1m])) by (le))` | Lower = better |
| Max consumer lag | `max(delivery_consumer_lag)` | Lower = better |
| DLQ rate | `sum(rate(delivery_dlq_total[1m]))` | Lower = better |
| GC pause p99 | `go_gc_duration_seconds{quantile="1"}` | Lower = better |
| RSS peak | `max(process_resident_memory_bytes)` | Below 256 MB |

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Perf Telemetry / Observability Engineer

### Coding Style
- All Prometheus metrics must be registered in the same function that creates the struct holding them (colocated registration). Do not scatter `MustRegister` calls.
- Histogram buckets must be explicitly defined for perf-critical paths -- never use `prometheus.DefBuckets` for latency metrics where the SLO target is < 100ms.
- pprof imports must be behind a `PPROF_ENABLED` guard. Use `import _ "net/http/pprof"` only when enabled.
- No metric labels with unbounded cardinality (event ID, user ID, etc.). If unsure, check: "can this label have more than 100 unique values?" If yes, do not use it.

### Dev Commands
```bash
# Verify metrics are exposed correctly
curl -s http://localhost:8081/metrics | grep ingest_latency_seconds_bucket | head -15
curl -s http://localhost:8082/metrics | grep delivery_grpc_call_seconds_bucket | head -15

# Check cardinality
curl -s http://localhost:8081/metrics | wc -l   # should be < 3000
curl -s http://localhost:8082/metrics | wc -l   # should be < 5000

# Capture and view pprof
curl -o /tmp/cpu.prof 'http://localhost:8081/debug/pprof/profile?seconds=10'
go tool pprof -http=:6060 /tmp/cpu.prof

# Start observability stack
docker compose -f deployments/docker-compose.yml --profile observability up -d
```

### Before You Commit Checklist
- [ ] No new metric label with unbounded cardinality
- [ ] Histogram buckets documented in the metric Help string or this plan
- [ ] `go test ./... -race` passes (metric registration is safe under race detector)
- [ ] After `docker compose up`, `curl /metrics` shows the new metric
- [ ] Dashboard JSON is valid (paste into Grafana import to verify)

### Guardrails
- Never add event-level fields (`event_id`, `event_type`, `source`, `subject`) as Prometheus labels.
- Never use `prometheus.DefBuckets` for latency histograms where the SLO is < 100ms.
- pprof endpoints must never be exposed without `PPROF_ENABLED=true`.
- Grafana dashboard JSON must use UID-based datasource references, not name-based.
- perf-run annotations must include the `perf-run` tag to avoid polluting other dashboards.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Perf Telemetry / Observability Engineer

### Flow / Architecture
- Every service exposes `/metrics` (Prometheus) and optionally `/debug/pprof/*` (Go profiling).
- Prometheus scrapes all services at 5s intervals. Grafana queries Prometheus for dashboard data.
- Two perf-focused Grafana dashboards: "Perf Run Overview" for throughput/latency/errors/lag, and "Perf Deep Dive" for Go runtime/stage breakdowns/size distributions.

### Key Engineering Decisions + Tradeoffs
- Custom histogram buckets (not `DefBuckets`) for sub-20ms resolution on ingest and sub-50ms on delivery. Tradeoff: more buckets = slightly more Prometheus storage, but necessary for meaningful percentile accuracy at our SLO targets.
- pprof gated behind env var: prevents accidental exposure in production, but requires restart to enable. Acceptable for perf testing (always-on in docker-compose).
- Grafana annotations for run correlation instead of Prometheus labels: avoids cardinality explosion from `run_id`, uses native Grafana feature.
- Separate "Kafka produce" and "gRPC call" latency histograms alongside the total latency: enables stage-by-stage bottleneck identification without changing the total latency metric.

### Limits of MVP + Next Steps
- No distributed tracing (OpenTelemetry traces across ingest -> Kafka -> delivery). Add in v2 for per-event latency tracking.
- No alerting rules (Prometheus alertmanager). Add alerts for consumer lag growth and DLQ rate spikes.
- No automated perf regression detection. Future: compare current run metrics against a baseline using CI.
- Grafana dashboards are static JSON. Future: use Grafonnet or Terraform for dashboard-as-code.

### How to Run Locally + How to Validate
- Start everything with observability: `docker compose -f deployments/docker-compose.yml --profile e2e --profile observability up -d`.
- Open Grafana at `http://localhost:3000` (admin/admin).
- Run a load test, then check the "PubSub Perf Run Overview" dashboard.
- For profiling: `curl -o cpu.prof 'http://localhost:8081/debug/pprof/profile?seconds=30'` then `go tool pprof -http=:6060 cpu.prof`.

---

## READY FOR APPROVAL

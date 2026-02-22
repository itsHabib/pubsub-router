# /docs/perf/PERF_PLAN.md -- Performance Analysis Plan

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **message routing system** in which we **accept generic event envelopes via HTTP, route them through Kafka topics, and deliver them to subscriber endpoints (gRPC) with retries, DLQ, and full observability -- all manageable through an Admin UI and API**. This document defines the **performance analysis methodology**: KPIs, acceptance thresholds, test matrix, bottleneck identification, regression criteria, and run reporting format.

### Role + Scope (fill in)
- **Role:** Performance Analyst
- **Scope:** Performance KPIs/SLIs for MVP, acceptance thresholds, test matrix with priorities, analysis methodology for bottleneck identification and regression detection, run reporting format, baseline management. I do NOT own implementation code, load test tooling setup, telemetry instrumentation, or infrastructure provisioning.
- **File you will write:** `/docs/perf/PERF_PLAN.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** Define measurable performance KPIs/SLIs covering ingest latency, delivery latency, throughput, retry amplification, DLQ rate, backlog behavior, and resource utilization.
- **FR2:** Establish MVP acceptance thresholds for each KPI -- local docker-compose environment targets (not production guarantees).
- **FR3:** Define a prioritized test matrix (P0/P1/P2) with execution order so testing can start quickly with high-value scenarios.
- **FR4:** Define analysis methodology for identifying bottlenecks (CPU, memory, goroutines, Kafka, gRPC) and regressions between runs.
- **FR5:** Define a reporting format for each performance run that enables comparison across runs.
- **FR6:** Define regression triage process for when a run produces worse results than baseline.
- **Tests required:** performance test scenarios validated against KPI thresholds; regression detected via baseline comparison.
- **Metrics required:** Prometheus histograms/counters exposed by ingest and delivery services; Go runtime metrics; Kafka consumer lag.

## Non-Functional Requirements
- Language/runtime: Go 1.22+ for all backend services; performance tests use Go benchmarks + external load generators (`hey` or `vegeta`).
- Local dev: `docker-compose up` brings up Kafka (KRaft), all services, Prometheus, Grafana, and a sample gRPC echo target.
- Observability: `/metrics` on every service + Grafana dashboards for real-time monitoring during test runs.
- Safety: performance tests must not corrupt system state; tests are read-only or use dedicated test topics/subscriptions.
- Documentation: this plan + run reports stored in `/docs/perf/runs/`.
- Performance: benchmarks target the critical paths -- ingest publish and delivery push.

---

## Assumptions / System Model
- **Deployment environment:** local docker-compose for MVP. All performance numbers are local-environment targets. Production targets will differ based on hardware, network, and Kafka cluster sizing.
- **Resource baseline:** Docker Desktop with 4+ CPU cores, 8+ GB RAM allocated. Kafka single-broker (KRaft mode). All services single-instance.
- **Failure modes relevant to perf:** Kafka slow/unavailable (ingest latency spikes, delivery stalls), gRPC target slow (delivery backlog grows), high retry rate (amplification), consumer lag growth (delivery falling behind).
- **Delivery guarantees:** at-least-once. Duplicate deliveries on crash recovery are expected and do not count as performance failures.
- **Warm-up:** all benchmarks include a warm-up phase (discard first 10% of measurements) to avoid cold-start JIT/connection-setup skew.

---

## Data Model (as relevant to your role)

### KPI Definitions

| KPI ID | Name | Description | Unit | Source Metric |
|--------|------|-------------|------|---------------|
| KPI-1 | Ingest p50 Latency | Median time from HTTP request receipt to Kafka broker ack | ms | `ingest_latency_seconds` (p50) |
| KPI-2 | Ingest p95 Latency | 95th percentile ingest latency | ms | `ingest_latency_seconds` (p95) |
| KPI-3 | Ingest p99 Latency | 99th percentile ingest latency | ms | `ingest_latency_seconds` (p99) |
| KPI-4 | Ingest Throughput | Sustained publish rate | events/s | `rate(ingest_events_total[1m])` |
| KPI-5 | Delivery p50 Latency | Median time from Kafka consume to gRPC target ack | ms | `delivery_latency_seconds` (p50) |
| KPI-6 | Delivery p95 Latency | 95th percentile delivery latency | ms | `delivery_latency_seconds` (p95) |
| KPI-7 | Delivery p99 Latency | 99th percentile delivery latency | ms | `delivery_latency_seconds` (p99) |
| KPI-8 | Delivery Throughput | Sustained delivery rate per subscription | events/s | `rate(delivery_success_total[1m])` |
| KPI-9 | Retry Amplification | Ratio of total delivery attempts to unique events | ratio | `(delivery_success_total + delivery_retries_total) / delivery_success_total` |
| KPI-10 | DLQ Rate | Fraction of events routed to DLQ | % | `delivery_dlq_total / (delivery_success_total + delivery_dlq_total + delivery_filtered_total)` |
| KPI-11 | Consumer Lag | Outstanding messages not yet consumed per subscription | messages | `delivery_consumer_lag` |
| KPI-12 | Backlog Drain Rate | Rate at which consumer lag decreases after load stops | messages/s | delta(`delivery_consumer_lag`) / time |
| KPI-13 | CPU Utilization | Per-service CPU usage under load | % cores | `process_cpu_seconds_total` (rate) |
| KPI-14 | Memory (RSS) | Per-service resident memory under sustained load | MB | `process_resident_memory_bytes` |
| KPI-15 | Goroutine Count | Active goroutines per service under load | count | `go_goroutines` |

### MVP Acceptance Thresholds

These are **local docker-compose environment targets**. They are not production SLOs.

| KPI ID | Threshold | Pass Condition |
|--------|-----------|----------------|
| KPI-1 | < 5 ms | p50 ingest latency under sustained 10k events/s |
| KPI-2 | < 20 ms | p95 ingest latency under sustained 10k events/s |
| KPI-3 | < 50 ms | p99 ingest latency under sustained 10k events/s |
| KPI-4 | >= 10,000 events/s | Sustained for 60s with < 1% error rate |
| KPI-5 | < 10 ms | p50 delivery latency (echo target, 0ms processing) |
| KPI-6 | < 50 ms | p95 delivery latency (echo target, 0ms processing) |
| KPI-7 | < 100 ms | p99 delivery latency (echo target, 0ms processing) |
| KPI-8 | >= 5,000 events/s | Per subscription, sustained for 60s |
| KPI-9 | < 1.05 | Under normal conditions (< 5% retry overhead) |
| KPI-10 | 0% | Under normal conditions (no DLQ events) |
| KPI-11 | < 1,000 | Steady state at target throughput |
| KPI-12 | >= 80% of peak delivery throughput | After load stops, lag drains at near-peak rate |
| KPI-13 | < 200% (2 cores) per service | Under sustained target throughput |
| KPI-14 | < 256 MB per service | Steady state (no unbounded growth over 5 min) |
| KPI-15 | < 500 per service | Stable count (no goroutine leaks over 5 min) |

### Interpreting Conflicting Signals

When KPIs conflict (e.g., high throughput but unacceptable p99), use this decision framework:

1. **Latency trumps throughput.** If p99 exceeds threshold, the run FAILS even if throughput target is met. Rationale: tail latency indicates contention or resource exhaustion that will worsen under higher load.
2. **Error rate is a hard stop.** If error rate exceeds 1% at target throughput, the run FAILS regardless of latency/throughput numbers. Investigate error types before tuning.
3. **Resource utilization is a warning, not a gate.** If CPU/memory exceeds threshold but latency and throughput pass, flag as WARNING for investigation but do not fail the run.
4. **Goroutine leaks are a FAIL.** If goroutine count grows monotonically over a 5-minute window (> 10% growth after warm-up), the run FAILS. Leaks indicate a bug, not a performance issue.

---

## APIs (as relevant to your role)

N/A -- the Performance Analyst does not define new APIs. Performance data is consumed from existing Prometheus metrics endpoints:

- Ingest: `http://localhost:8081/metrics`
- Delivery: `http://localhost:8082/metrics`
- Prometheus queries: `http://localhost:9090/api/v1/query`
- Grafana dashboards: `http://localhost:3000`

### Key PromQL Queries for Analysis

```promql
# Ingest throughput (events/s)
rate(ingest_events_total{status="success"}[1m])

# Ingest latency percentiles
histogram_quantile(0.50, rate(ingest_latency_seconds_bucket[1m]))
histogram_quantile(0.95, rate(ingest_latency_seconds_bucket[1m]))
histogram_quantile(0.99, rate(ingest_latency_seconds_bucket[1m]))

# Delivery throughput per subscription
rate(delivery_success_total[1m])

# Delivery latency percentiles
histogram_quantile(0.50, rate(delivery_latency_seconds_bucket[1m]))
histogram_quantile(0.95, rate(delivery_latency_seconds_bucket[1m]))
histogram_quantile(0.99, rate(delivery_latency_seconds_bucket[1m]))

# Retry amplification
(sum(rate(delivery_success_total[1m])) + sum(rate(delivery_retries_total[1m]))) / sum(rate(delivery_success_total[1m]))

# DLQ rate
sum(rate(delivery_dlq_total[1m])) / (sum(rate(delivery_success_total[1m])) + sum(rate(delivery_dlq_total[1m])) + sum(rate(delivery_filtered_total[1m])))

# Consumer lag
delivery_consumer_lag

# Resource utilization
rate(process_cpu_seconds_total[1m])
process_resident_memory_bytes
go_goroutines
```

---

## Architecture / Component Boundaries (as relevant)

### Performance Test Topology

```
                 Load Generator (hey/vegeta)
                        |
                        | HTTP POST /v1/events
                        v
                  +-----------+
                  |  Ingest   |  :8081  (measure: ingest latency + throughput)
                  +-----+-----+
                        |
                        | Kafka produce
                        v
                  +-----------+
                  |   Kafka   |  :9092  (measure: consumer lag)
                  +-----+-----+
                        |
                        | Kafka consume
                        v
                  +-----------+
                  | Delivery  |  :8082  (measure: delivery latency + throughput)
                  +-----+-----+
                        |
                        | gRPC push
                        v
                  +-----------+
                  | Echo Tgt  |  :50051  (measure: end-to-end latency)
                  +-----------+

Observability:
  All services --> Prometheus :9090 --> Grafana :3000
  Load generator --> stdout/file (hey/vegeta reports)
```

### Test Matrix

Tests are prioritized P0 (must run first, gate further work), P1 (run after P0 passes, important for MVP confidence), P2 (run if time permits, informational).

| ID | Priority | Scenario | Load Profile | Duration | KPIs Measured | Pass Criteria |
|----|----------|----------|-------------- |----------|---------------|---------------|
| T1 | **P0** | Baseline smoke | 100 events/s, 1 topic, 1 subscription, echo target | 30s | All KPIs | System functional; no errors |
| T2 | **P0** | Ingest throughput ceiling | Ramp 1k -> 5k -> 10k -> 15k events/s; 1 topic; no subscriptions | 60s per step | KPI-1..4, KPI-13..15 | KPI-4 >= 10k events/s; KPI-2 < 20ms at 10k |
| T3 | **P0** | Delivery throughput ceiling | Pre-load 100k events into Kafka; 1 subscription; echo target (0ms) | Until drained | KPI-5..8, KPI-11..15 | KPI-8 >= 5k events/s; KPI-6 < 50ms |
| T4 | **P1** | Combined ingest + delivery | 10k events/s sustained; 1 topic; 1 subscription; echo target | 120s | All KPIs | All thresholds met simultaneously |
| T5 | **P1** | Multi-subscription fan-out | 10k events/s; 1 topic; 3 subscriptions; echo targets | 120s | KPI-4..8, KPI-11..15 | Per-sub delivery >= 3k events/s; ingest unaffected |
| T6 | **P1** | Retry amplification | 5k events/s; 1 subscription; target fails 30% of requests (nack) | 120s | KPI-9, KPI-5..7, KPI-13..15 | KPI-9 < 1.5; latency degrades < 2x vs T4 |
| T7 | **P1** | DLQ under failure | 1k events/s; 1 subscription; target always fails; retry_max=3 | 60s | KPI-10, KPI-9, KPI-13..14 | KPI-10 = 100%; DLQ write throughput >= 500 events/s |
| T8 | **P2** | Backlog drain | Pre-load 500k events; delivery stopped 60s; restart delivery | Until lag=0 | KPI-11, KPI-12, KPI-13..15 | Drain rate >= 80% of T3 throughput |
| T9 | **P2** | Sustained soak | 5k events/s; 1 topic; 1 subscription; echo target | 10 min | KPI-14, KPI-15, KPI-2, KPI-6 | No memory growth > 10%; no goroutine leaks |

### Execution Order

```
Phase 1 (Gate): T1 (smoke) -- must pass before any other test
Phase 2 (Ceiling): T2 (ingest ceiling), T3 (delivery ceiling) -- can run in parallel
Phase 3 (Combined): T4 (combined), T5 (fan-out) -- run after Phase 2 passes
Phase 4 (Failure): T6 (retry), T7 (DLQ) -- run after Phase 3
Phase 5 (Endurance): T8 (drain), T9 (soak) -- run if time permits
```

### Analysis Methodology for Bottleneck Identification

When a KPI fails its threshold, follow this triage path:

**Ingest latency too high (KPI-2/3 fail):**
1. Check `ingest_latency_seconds` histogram -- is it bimodal (GC pauses) or uniformly high?
2. Check CPU utilization -- if > 150%, profile with `go tool pprof` (CPU).
3. Check Kafka produce latency -- query `kafka_produce_latency_seconds` if available, or measure with `kcat` round-trip.
4. Check memory / GC -- `go tool pprof` heap profile; look for allocation hotspots in validation or JSON marshaling.
5. Check goroutine count -- if growing, inspect with `goroutine` profile.

**Delivery latency too high (KPI-6/7 fail):**
1. Check gRPC target response time -- is the echo target slow? Measure directly with `grpcurl`.
2. Check Kafka consumer fetch latency -- are fetches batching too aggressively?
3. Check if retries are inflating the histogram -- filter by `attempt=1` if possible.
4. Check CPU on delivery service -- profile if > 150%.
5. Check consumer lag -- if lag is growing, delivery is not keeping up (throughput problem, not latency).

**Throughput below target (KPI-4/8 fail):**
1. Check error rate -- are events being rejected/dropped?
2. Check Kafka partition count -- single partition limits parallelism for delivery.
3. Check if producer is batching efficiently -- `franz-go` producer settings.
4. Check network -- is docker networking the bottleneck? Test with `iperf3` between containers.
5. Check if sequential per-partition processing is the limit -- consumer is blocked on gRPC call.

**Resource utilization exceeds warning (KPI-13/14/15):**
1. CPU: `go tool pprof` CPU profile for 30s under load. Look for hot functions.
2. Memory: `go tool pprof` heap profile. Check for large allocations in JSON parsing, Kafka message buffers, or gRPC serialization.
3. Goroutines: `go tool pprof` goroutine profile. Check for leaked goroutines from subscription lifecycle changes.

---

## Correctness Invariants (must be explicit)

### Regression Criteria

A performance **regression** is detected when a KPI degrades beyond the defined tolerance compared to the established baseline:

| Regression Type | Detection Rule | Severity |
|----------------|----------------|----------|
| Latency regression | p95 or p99 increases by > 20% vs baseline | FAIL |
| Throughput regression | Peak throughput decreases by > 15% vs baseline | FAIL |
| Resource regression | Steady-state memory or CPU increases by > 25% vs baseline | WARNING |
| Goroutine leak | Goroutine count grows > 10% over 5-minute window | FAIL |
| Error rate regression | Error rate increases by > 0.5 percentage points vs baseline | FAIL |

### Baseline Management

1. **Establishing a baseline:** Run T1-T4 on a clean environment (fresh docker-compose, no prior data). Record all KPI values. This becomes `baseline-v1`.
2. **Baseline storage:** Save baseline results as a JSON file: `/docs/perf/runs/baseline-v<N>.json`.
3. **When to re-baseline:** After infrastructure changes (Kafka config, docker resource allocation, Go version upgrade), re-run T1-T4 and establish a new baseline version.
4. **Comparison:** Every subsequent run is compared against the latest baseline. The run report includes a delta column showing `(current - baseline) / baseline * 100%`.

### Regression Triage Checklist

When a run produces worse results than the baseline:

- [ ] 1. **Verify environment parity.** Same docker resource allocation? Same Kafka config? Same Go version? Same host load (check `uptime` / `top` for noisy neighbors)?
- [ ] 2. **Reproduce.** Run the failing test 3 times. Is the regression consistent (> 2 of 3 runs show it)?
- [ ] 3. **Isolate the change.** What commits landed since the last passing run? `git log --oneline baseline..HEAD`.
- [ ] 4. **Bisect if needed.** If multiple commits, binary search with `git bisect` running the failing test at each step.
- [ ] 5. **Profile the hot path.** Capture `pprof` CPU and heap profiles during the failing test. Compare flame graphs against baseline profiles (use `pprof -diff_base`).
- [ ] 6. **Check for contention.** Run with `-race` flag. Check mutex contention via `pprof mutex` profile.
- [ ] 7. **Check for GC pressure.** Compare `go_gc_duration_seconds` and `go_memstats_alloc_bytes_total` between runs.
- [ ] 8. **Document findings.** Update the run report with root cause and fix applied.

---

## Tests

### Performance Test Scenarios (mapped to Test Matrix)

Note: commands below use `hey` for illustration. In practice, use the `loadgen` binary defined in LOADTEST_PLAN.md -- e.g. `bin/loadgen --mode=e2e --rate=100 --duration=30s`.

**T1: Baseline Smoke (P0)**
```bash
# Setup: docker-compose up, create topic "perf-smoke", create subscription with echo target
# Load: 100 events/s for 30s
hey -n 3000 -q 100 -c 10 -m POST \
  -H "Content-Type: application/json" \
  -D tests/testdata/event.json \
  http://localhost:8081/v1/events?topic=perf-smoke
# Verify: zero errors, all events delivered, metrics populated
```

**T2: Ingest Throughput Ceiling (P0)**
```bash
# Setup: create topic "perf-ingest" (6 partitions), no subscriptions
# Ramp: 1k, 5k, 10k, 15k events/s -- 60s each step
for RATE in 1000 5000 10000 15000; do
  echo "=== Rate: $RATE events/s ==="
  hey -n $((RATE * 60)) -q $RATE -c 50 -m POST \
    -H "Content-Type: application/json" \
    -D tests/testdata/event.json \
    http://localhost:8081/v1/events?topic=perf-ingest
  sleep 5  # cooldown between steps
done
# Capture: hey summary (throughput, latency percentiles, error rate)
# Capture: Prometheus snapshot of ingest_latency_seconds, ingest_events_total
```

**T3: Delivery Throughput Ceiling (P0)**
```bash
# Setup: pre-produce 100k events to Kafka topic "perf-delivery" via ingest
# Then create subscription pointing to echo target
# Measure: time to drain all 100k events; delivery_latency_seconds percentiles
# Monitor: delivery_consumer_lag until it reaches 0
```

**T4: Combined Ingest + Delivery (P1)**
```bash
# Setup: topic "perf-combined" + subscription with echo target
# Load: 10k events/s for 120s
hey -n 1200000 -q 10000 -c 100 -m POST \
  -H "Content-Type: application/json" \
  -D tests/testdata/event.json \
  http://localhost:8081/v1/events?topic=perf-combined
# Monitor: all KPIs simultaneously via Grafana
```

**T6: Retry Amplification (P1)**
```bash
# Setup: topic + subscription targeting a mock gRPC server that nacks 30% of requests
# Load: 5k events/s for 120s
# Measure: retry_amplification = (success + retries) / success
# Verify: KPI-9 < 1.5
```

**T7: DLQ Under Failure (P1)**
```bash
# Setup: topic + subscription (retry_max=3) targeting mock that always fails
# Load: 1k events/s for 60s
# Verify: all events end up in DLQ; delivery_dlq_total matches ingest count
```

### Commands Summary
```bash
# Go micro-benchmarks (no docker required)
go test ./internal/ingest/... -bench BenchmarkPublishHandler -benchmem -benchtime=10s
go test ./internal/delivery/... -bench BenchmarkDeliveryWorker -benchmem -benchtime=10s

# Integration perf tests (docker-compose required)
docker-compose -f deployments/docker-compose.yml up -d
# Run test scenarios T1-T9 as described above

# Profile during load
go tool pprof http://localhost:8081/debug/pprof/profile?seconds=30   # ingest CPU
go tool pprof http://localhost:8081/debug/pprof/heap                  # ingest heap
go tool pprof http://localhost:8082/debug/pprof/profile?seconds=30   # delivery CPU
go tool pprof http://localhost:8082/debug/pprof/heap                  # delivery heap
```

---

## Benchmarks + "Success"

### What to Measure

| Layer | Metric | Tool | Target |
|-------|--------|------|--------|
| Ingest (micro) | handler throughput + allocations | `go test -bench` | >= 50k ops/s (no Kafka) |
| Ingest (integration) | end-to-end publish throughput | `hey` / `vegeta` | >= 10k events/s |
| Ingest (integration) | publish latency p50/p95/p99 | `hey` + Prometheus | p50 < 5ms, p95 < 20ms, p99 < 50ms |
| Delivery (micro) | worker loop throughput | `go test -bench` | >= 50k ops/s (mock Kafka + gRPC) |
| Delivery (integration) | consume-to-deliver throughput | Prometheus | >= 5k events/s per sub |
| Delivery (integration) | delivery latency p50/p95/p99 | Prometheus | p50 < 10ms, p95 < 50ms, p99 < 100ms |
| System | memory per service | Prometheus | < 256 MB steady state |
| System | goroutine stability | Prometheus | stable count over 5 min |

### Success Definition

**MVP performance is ACCEPTED when:**
1. All P0 tests (T1, T2, T3) pass their KPI thresholds.
2. All P1 tests (T4, T5, T6, T7) pass their KPI thresholds.
3. No goroutine leaks detected in any test.
4. No unbounded memory growth over a 5-minute soak window.

**MVP performance is PROVISIONALLY ACCEPTED when:**
1. All P0 tests pass.
2. P1 tests pass with latency thresholds relaxed by up to 2x (documented as known limitation).
3. P2 tests are informational only -- failures are documented but do not block.

---

# Please produce (no code yet):

## 1) Recommended API Surface

N/A -- the Performance Analyst does not create new APIs. Performance analysis consumes existing Prometheus metrics endpoints exposed by ingest (:8081/metrics) and delivery (:8082/metrics) services. Grafana dashboards at :3000 provide visualization.

## 2) Folder Structure

```
docs/perf/
|-- PERF_PLAN.md              # This document
|-- LOADTEST_PLAN.md           # Load test tooling and scripts (peer document)
|-- TELEMETRY_PLAN.md          # Telemetry instrumentation plan (peer document)
|-- runs/
|   |-- baseline-v1.json      # First baseline KPI snapshot
|   |-- run-YYYY-MM-DD-NNN.md # Individual run reports
|   |-- run-template.md       # Report template (see below)
```

## 3) Step-by-step Task Plan

See "Tighten the plan into 4-9 small tasks" below.

## 4) Benchmark Plan

See **Benchmarks + "Success"** section above. Key success gates:
- Ingest: >= 10k events/s, p95 < 20ms
- Delivery: >= 5k events/s per subscription, p95 < 50ms
- Memory: < 256 MB per service steady state
- Goroutines: stable (no leaks)

---

# Tighten the plan into 4-9 small tasks (STRICT)

### Task 1: Establish Baseline Smoke Benchmark (T1)
- **Outcome:** Run T1 (baseline smoke). Confirm system is functional and metrics are populated. Record initial KPI values. Validate that Prometheus queries return expected data. Create `baseline-v1.json` and `run-template.md`.
- **Files to create/modify:** `docs/perf/runs/baseline-v1.json`, `docs/perf/runs/run-template.md`
- **Exact verification commands:**
  ```bash
  docker-compose -f deployments/docker-compose.yml up -d
  # Create topic + subscription via admin API
  hey -n 3000 -q 100 -c 10 -m POST -H "Content-Type: application/json" \
    -D tests/testdata/event.json http://localhost:8081/v1/events?topic=perf-smoke
  # Verify: hey reports 0 errors; curl Prometheus for metric values
  curl -s 'http://localhost:9090/api/v1/query?query=ingest_events_total' | jq .
  curl -s 'http://localhost:9090/api/v1/query?query=delivery_success_total' | jq .
  ```
- **Suggested commit message:** `perf: establish baseline smoke benchmark and run report template`

### Task 2: Ingest Throughput + Latency Profiling (T2)
- **Outcome:** Run T2 (ingest ceiling). Determine maximum ingest throughput. Record p50/p95/p99 latency at each load step. Identify the throughput ceiling and the resource that limits it (CPU, Kafka produce, network). Write run report.
- **Files to create/modify:** `docs/perf/runs/run-ingest-ceiling.md`
- **Exact verification commands:**
  ```bash
  # Run T2 ramp script (1k/5k/10k/15k events/s steps)
  # Capture hey output at each step
  # Capture pprof CPU profile at peak load:
  go tool pprof http://localhost:8081/debug/pprof/profile?seconds=30
  # Verify KPI-2 < 20ms and KPI-4 >= 10k from hey report
  ```
- **Suggested commit message:** `perf: ingest throughput ceiling test and latency profiling`

### Task 3: Delivery Throughput + Latency Profiling (T3)
- **Outcome:** Run T3 (delivery ceiling). Pre-load Kafka topic, measure drain rate. Record p50/p95/p99 delivery latency. Identify delivery throughput ceiling. Write run report.
- **Files to create/modify:** `docs/perf/runs/run-delivery-ceiling.md`
- **Exact verification commands:**
  ```bash
  # Pre-produce 100k events, then start subscription
  # Monitor: delivery_consumer_lag via Prometheus until 0
  # Capture delivery_latency_seconds percentiles
  # Capture pprof profiles on delivery service
  go tool pprof http://localhost:8082/debug/pprof/profile?seconds=30
  # Verify KPI-6 < 50ms and KPI-8 >= 5k from Prometheus
  ```
- **Suggested commit message:** `perf: delivery throughput ceiling test and latency profiling`

### Task 4: Combined + Fan-out + Failure Scenario Tests (T4-T7)
- **Outcome:** Run T4 (combined), T5 (fan-out), T6 (retry), T7 (DLQ). Validate that combined ingest+delivery meets thresholds simultaneously. Measure retry amplification and DLQ throughput. Write run reports.
- **Files to create/modify:** `docs/perf/runs/run-combined.md`, `docs/perf/runs/run-failure-scenarios.md`
- **Exact verification commands:**
  ```bash
  # T4: 10k events/s, 120s, verify all KPIs
  hey -n 1200000 -q 10000 -c 100 -m POST -H "Content-Type: application/json" \
    -D tests/testdata/event.json http://localhost:8081/v1/events?topic=perf-combined
  # T6: 5k events/s with 30% failure target
  # T7: 1k events/s with always-fail target
  # Verify: KPI-9 < 1.5, KPI-10 = 100% for T7
  ```
- **Suggested commit message:** `perf: combined throughput, fan-out, retry, and DLQ scenario tests`

### Task 5: Backlog Drain + Soak Tests (T8-T9)
- **Outcome:** Run T8 (backlog drain) and T9 (10-minute soak). Validate drain rate and resource stability. Confirm no memory leaks or goroutine leaks over sustained period. Write run reports.
- **Files to create/modify:** `docs/perf/runs/run-endurance.md`
- **Exact verification commands:**
  ```bash
  # T8: pre-load 500k events, stop delivery 60s, restart, measure drain
  # T9: 5k events/s for 10 minutes, monitor memory + goroutines
  # Verify: memory growth < 10%, goroutine count stable
  curl -s 'http://localhost:9090/api/v1/query?query=process_resident_memory_bytes' | jq .
  curl -s 'http://localhost:9090/api/v1/query?query=go_goroutines' | jq .
  ```
- **Suggested commit message:** `perf: backlog drain and soak endurance tests`

### Task 6: Regression Framework + Comparison Report
- **Outcome:** Define the automated regression comparison script that reads baseline JSON and current run JSON, computes deltas, and flags regressions per the defined criteria. Document the process for establishing new baselines after infrastructure changes. Finalize the run report template with comparison columns.
- **Files to create/modify:** `docs/perf/runs/run-template.md` (update with comparison format), `docs/perf/runs/baseline-v1.json` (finalize schema)
- **Exact verification commands:**
  ```bash
  # Validate baseline JSON schema is complete
  cat docs/perf/runs/baseline-v1.json | jq '.kpis | keys'
  # Verify run-template.md includes delta columns
  grep -c "delta" docs/perf/runs/run-template.md
  ```
- **Suggested commit message:** `perf: regression framework and comparison report template`

---

### Top 3 Risks/Unknowns

**Risk 1: Docker Desktop resource variance makes benchmarks unreliable across machines.**
- Validation: Run T1 three times on the same machine. Measure coefficient of variation (CV) for throughput and p95 latency. If CV > 15%, document minimum resource requirements and add a pre-flight check (CPU count, memory allocation) to the test runner.
- Time: ~10 minutes.

**Risk 2: `hey` or `vegeta` may become the bottleneck before the ingest service does at 10k+ events/s.**
- Validation: Run `hey` against a no-op HTTP server (just returns 200) at 15k requests/s. If `hey` cannot sustain the rate, switch to `vegeta` (better for constant-rate load) or use multiple `hey` instances in parallel.
- Time: ~5 minutes.

**Risk 3: Prometheus histogram bucket boundaries may not capture meaningful percentiles at our target latencies.**
- Validation: Check the default histogram bucket boundaries in `internal/metrics/metrics.go`. For ingest (target p95 < 20ms), buckets should include 1ms, 2ms, 5ms, 10ms, 20ms, 50ms, 100ms. If default buckets are too coarse, propose tighter boundaries for latency histograms.
- Time: ~5 minutes.

---

# Run Report Template

Each performance test run produces a report following this format:

```markdown
# Performance Run Report: <Scenario Name>

## Run Metadata
- **Date:** YYYY-MM-DD HH:MM UTC
- **Run ID:** run-YYYY-MM-DD-NNN
- **Baseline:** baseline-v<N>
- **Git SHA:** <commit hash>
- **Environment:**
  - Docker Desktop: <version>, <CPU cores>, <RAM allocated>
  - Go: <version>
  - Kafka: <version>, <partitions>, <replication>
  - Host: <OS>, <CPU model>, <total RAM>
  - Host load at start: <uptime output>

## Test Configuration
- **Scenario:** T<N> - <name>
- **Load profile:** <rate> events/s, <concurrency> clients, <duration>
- **Topic config:** <name>, <partitions>
- **Subscription config:** <target>, <retry policy>, <filter>

## Results

| KPI | Baseline | Current | Delta | Threshold | Status |
|-----|----------|---------|-------|-----------|--------|
| Ingest p50 (ms) | X.X | X.X | +X% | < 5 | PASS/FAIL |
| Ingest p95 (ms) | X.X | X.X | +X% | < 20 | PASS/FAIL |
| Ingest p99 (ms) | X.X | X.X | +X% | < 50 | PASS/FAIL |
| Ingest throughput (events/s) | X | X | -X% | >= 10000 | PASS/FAIL |
| Delivery p50 (ms) | X.X | X.X | +X% | < 10 | PASS/FAIL |
| Delivery p95 (ms) | X.X | X.X | +X% | < 50 | PASS/FAIL |
| Delivery p99 (ms) | X.X | X.X | +X% | < 100 | PASS/FAIL |
| Delivery throughput (events/s) | X | X | -X% | >= 5000 | PASS/FAIL |
| Retry amplification | X.XX | X.XX | +X% | < 1.05 | PASS/FAIL |
| DLQ rate (%) | X.X | X.X | +X pp | 0 | PASS/FAIL |
| Consumer lag | X | X | +X% | < 1000 | PASS/FAIL |
| Ingest CPU (% cores) | X.X | X.X | +X% | < 200 | PASS/WARN |
| Ingest memory (MB) | X | X | +X% | < 256 | PASS/WARN |
| Delivery CPU (% cores) | X.X | X.X | +X% | < 200 | PASS/WARN |
| Delivery memory (MB) | X | X | +X% | < 256 | PASS/WARN |
| Ingest goroutines | X | X | +X% | stable | PASS/FAIL |
| Delivery goroutines | X | X | +X% | stable | PASS/FAIL |

## Error Summary
- Total requests: X
- Successful: X (X%)
- Failed: X (X%)
- Error breakdown: <status codes and counts>

## Notable Observations
- <Grafana screenshot links or descriptions>
- <pprof flame graph observations>
- <Any anomalies, GC pauses, network issues>

## Conclusion
- **Overall:** PASS / PROVISIONAL PASS / FAIL
- **Regressions found:** <none / list>
- **Action items:** <none / list of follow-ups>
```

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Performance Analyst

### Coding Style
- All Prometheus histogram metrics for latency MUST use custom buckets tuned to expected ranges: `[]float64{0.001, 0.002, 0.005, 0.01, 0.02, 0.05, 0.1, 0.25, 0.5, 1.0}` (seconds). Do not use default buckets.
- Benchmark functions must follow Go convention: `BenchmarkXxx(b *testing.B)` with `-benchmem` always included.
- Performance-critical paths (ingest handler, delivery worker loop) must avoid allocations in the hot path where possible. Use `sync.Pool` for reusable buffers if allocation profiling shows pressure.

### Dev Commands
```bash
# Run all micro-benchmarks
go test ./internal/ingest/... -bench . -benchmem -benchtime=10s
go test ./internal/delivery/... -bench . -benchmem -benchtime=10s

# CPU profile under load
go tool pprof http://localhost:8081/debug/pprof/profile?seconds=30
go tool pprof http://localhost:8082/debug/pprof/profile?seconds=30

# Heap profile
go tool pprof http://localhost:8081/debug/pprof/heap
go tool pprof http://localhost:8082/debug/pprof/heap

# Compare pprof profiles (regression analysis)
go tool pprof -diff_base old.prof new.prof

# Load test (integration)
hey -n 100000 -q 10000 -c 50 -m POST -H "Content-Type: application/json" \
  -D tests/testdata/event.json http://localhost:8081/v1/events?topic=perf-test
```

### Before You Commit Checklist
- [ ] Run `go test -bench . -benchmem` and verify no significant regression in ops/s or allocs/op vs previous commit
- [ ] If modifying ingest handler or delivery worker: run T1 smoke test and compare against baseline
- [ ] Prometheus metric names and labels unchanged (breaking metric names breaks dashboards)
- [ ] Histogram bucket boundaries not modified without updating PERF_PLAN.md thresholds

### Guardrails
- Never remove or rename Prometheus metrics without updating Grafana dashboards and PERF_PLAN.md PromQL queries.
- Performance test topics/subscriptions must use a `perf-` prefix to avoid collision with functional tests.
- Do not run performance tests against shared/production Kafka clusters.
- Baseline JSON files are append-only: create new versions (`baseline-v2.json`), never overwrite.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Performance Analyst

### Flow / Architecture
- Performance testing follows a phased approach: smoke (P0) -> ceiling tests (P0) -> combined (P1) -> failure scenarios (P1) -> endurance (P2).
- All KPIs are derived from Prometheus metrics exposed by ingest and delivery services.
- Regression detection compares current run KPI values against a stored baseline JSON file.

### Key Engineering Decisions + Tradeoffs
- MVP targets are local docker-compose only; production performance will require separate benchmarking with realistic infrastructure.
- Latency thresholds prioritized over throughput: a system that meets throughput but has unacceptable tail latency is considered failing.
- Histogram bucket boundaries are tuned to sub-20ms granularity for ingest and sub-50ms for delivery, enabling meaningful percentile analysis.
- Baseline management is version-controlled JSON files, not a database -- simple, auditable, diff-friendly.

### Limits of MVP + Next Steps
- No automated regression CI pipeline (manual comparison for MVP; automate in v2).
- No distributed tracing for end-to-end latency breakdown (add OpenTelemetry traces in v2).
- No chaos engineering (Kafka partition leader failover, network partitions) -- deferred to production readiness.
- Load generator limited to single machine; for higher throughput targets, use distributed load generation.

### How to Run Locally + How to Validate
- Start all services: `docker-compose -f deployments/docker-compose.yml up -d`.
- Run T1 smoke test to validate environment is healthy.
- Run T2/T3 to establish ingest and delivery ceilings.
- Compare results against `/docs/perf/runs/baseline-v1.json` thresholds.
- View real-time metrics in Grafana at `http://localhost:3000`.

---

## READY FOR APPROVAL

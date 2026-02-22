# Load Test Suite

End-to-end load-testing tool for the pubsub-router system, measuring ingest throughput, delivery latency, backlog-drain speed, and long-run stability.

## Overview

The suite exercises four scenarios:

- **Smoke** — 30 s sanity check at 100 events/s; confirms the full pipeline is wired up correctly.
- **Steady** — 5 m sustained run at 2 000 events/s; validates throughput and p95 latency under realistic load.
- **Soak** — 30 m stability run at 1 000 events/s; detects memory and goroutine leaks over time.
- **All** — runs smoke → steady → soak sequentially; stops on first failure.

Results are written as a JSON file and evaluated against configurable pass/fail thresholds. The `loadgen` binary exits 0 on pass, 1 if any threshold is breached.

## Prerequisites

The full local stack must be running:

```bash
make up
```

This starts Kafka, admin, ingest, delivery, fake-receiver, Prometheus, and Grafana with Docker Compose. Load tests run inside the Docker network — no host port mappings needed.

To stop the stack:

```bash
make down
```

## Quick Start

```bash
# Sanity check — 30 s, 100 events/s (fastest, use this to verify the stack is healthy)
make loadtest-smoke

# Steady-state baseline — 5 m, 2 000 events/s
make loadtest-steady

# Soak test — 30 m, 1 000 events/s, memory/goroutine leak detection
make loadtest-soak

# All three sequentially (~36 m)
make loadtest-all
```

Each target builds the `loadgen` Docker image automatically before running.

## All Make Targets

### Stack

| Target | Description |
|---|---|
| `make up` | Build and start the full stack (Kafka, admin, ingest, delivery, fake-receiver, Prometheus, Grafana) |
| `make down` | Stop and remove all stack containers |

### Build & Test

| Target | Description |
|---|---|
| `make build` | Build all Go service binaries (also builds the UI) |
| `make test` | Run the full Go test suite (`go test ./...`) |
| `make lint` | Run `go vet ./...` |

### Load Tests (stack must be running)

| Target | Scenario | Rate | Duration | Purpose |
|---|---|---|---|---|
| `make loadtest-build` | — | — | — | Build/rebuild the loadgen Docker image only |
| `make loadtest-smoke` | e2e | 100/s | 30 s | Quick pipeline sanity check |
| `make loadtest-steady` | e2e | 2 000/s | 5 m | Steady-state throughput + latency baseline |
| `make loadtest-soak` | e2e + soak | 1 000/s | 30 m | Memory/goroutine stability |
| `make loadtest-all` | all | — | ~36 m | Runs smoke → steady → soak sequentially |

## Modes

| Mode | Flag | Description |
|---|---|---|
| `publish-only` | `--mode=publish-only` | Publish events at a fixed rate; record ingest throughput and latency only |
| `e2e` | `--mode=e2e` | Publish events and wait for them to be delivered to a fake gRPC receiver; measures end-to-end latency and consumer lag |
| `backlog-drain` | `--mode=backlog-drain` | Pre-publish a backlog then measure drain throughput |
| soak | `--mode=e2e --soak` | Like e2e but also tracks memory and goroutine growth across the run |

## Flags Reference

| Flag | Default | Description |
|---|---|---|
| `--mode` | `publish-only` | Test mode: `publish-only`, `e2e`, or `backlog-drain` |
| `--ingest-url` | `http://localhost:8081` | Ingest service URL |
| `--delivery-url` | _(derived from ingest URL)_ | Delivery service URL |
| `--admin-url` | `http://localhost:8080` | Admin service URL |
| `--receiver-url` | `http://localhost:50052` | Fake receiver HTTP URL |
| `--receiver-grpc-addr` | `localhost:50051` | Fake receiver gRPC address |
| `--topic` | `loadtest` | Topic name to publish to |
| `--rate` | `1000` | Target publish rate in events/s |
| `--duration` | `60s` | How long to run (max `60m`) |
| `--payload-size` | `1024` | Event payload size in bytes (max 900 KB) |
| `--key-cardinality` | `100` | Number of distinct partition keys to cycle through |
| `--concurrency` | `10` | Number of concurrent publisher goroutines (max 100) |
| `--subscriptions` | `1` | Number of subscriptions to create in e2e / backlog-drain modes |
| `--target-delay-ms` | `0` | Artificial delay the fake receiver adds per event (ms) |
| `--target-fail-pct` | `0` | Percentage of events the fake receiver should reject (0–100) |
| `--warmup` | `5s` | Warmup period excluded from metrics |
| `--output` | _(stdout)_ | Path to write JSON results file |
| `--soak` | `false` | Enable soak mode: track memory/goroutine growth |
| `--setup` | `true` | Automatically create topic and subscriptions before the run |
| `--teardown` | `true` | Automatically delete topic and subscriptions after the run |

When running via `make loadtest-*`, the Docker environment variables `INGEST_URL`, `DELIVERY_URL`, `ADMIN_URL`, `RECEIVER_URL`, and `RECEIVER_GRPC_ADDR` are set automatically to the correct in-network service addresses.

## Baseline Results

Measured on a single-node Docker Desktop stack (1 Kafka broker, 1 partition per topic).

### Smoke — `make loadtest-smoke`

100 events/s · 30 s · e2e · 1 subscription · 256 B payload · 5 s warmup

```
Verdict: PASS
Ingest:   117 events/s  p50=1.0ms  p95=3.7ms  p99=14.4ms  errors=0.00%
Delivery: p50=0ms  p95=0ms  p99=0ms  lag=0

  error_rate_pct     actual=0.00%   target=≤1%      PASS
  publish_p95_ms     actual=3.7ms   target=≤20ms    PASS
  publish_throughput actual=117/s   target=≥95/s    PASS
  consumer_lag       actual=0       target=0        PASS
  delivery_p95_ms    actual=0ms     target=≤50ms    PASS
```

### Steady — `make loadtest-steady`

2 000 events/s · 5 m · e2e · 1 subscription · 1 KB payload · 20 concurrency · 15 s warmup

```
Verdict: PASS
Ingest:   2057 events/s  p50=0.5ms  p95=1.9ms  p99=8.8ms  errors=0.00%
Delivery: p50=0ms  p95=0ms  p99=0ms  lag=0

  error_rate_pct     actual=0.00%    target=≤1%       PASS
  publish_p95_ms     actual=1.9ms    target=≤20ms     PASS
  publish_throughput actual=2057/s   target=≥1900/s   PASS
  consumer_lag       actual=0        target=0         PASS
  delivery_p95_ms    actual=0ms      target=≤50ms     PASS
```

617 039 events published and delivered with zero failures over the 5-minute window.

## Output / Results

Each run prints a summary to stdout and optionally writes a JSON result file:

```
=== Load Test Results ===
Verdict: PASS
Ingest:   2057 events/s  p50=0.5ms  p95=1.9ms  p99=8.8ms  errors=0.00%
Delivery: p50=0ms  p95=0ms  p99=0ms  lag=0
Memory:   ingest=20MB  delivery=25MB
```

Full JSON schema:

```json
{
  "test_id": "3deb3895-...",
  "mode": "e2e",
  "verdict": "PASS",
  "publish": {
    "attempted": 617039,
    "succeeded": 617039,
    "failed": 0,
    "throughput_avg": 2056.8,
    "latency_p50_ms": 0.504,
    "latency_p95_ms": 1.896,
    "latency_p99_ms": 8.777,
    "error_rate_pct": 0
  },
  "delivery": {
    "total_delivered": 617039,
    "total_dlq": 0,
    "total_retries": 0,
    "consumer_lag_final": 0,
    "latency_p95_ms": 0
  },
  "system": {
    "ingest_memory_mb": 20.3,
    "delivery_memory_mb": 24.6
  },
  "thresholds": { "...": "..." }
}
```

Result files are saved to `tests/loadtest/results/` (git-ignored; only `.gitkeep` is tracked).

## Thresholds

Default pass/fail thresholds:

| Metric | Threshold |
|---|---|
| Ingest throughput | ≥ 95% of `--rate` |
| Ingest p95 latency | ≤ 20 ms |
| Delivery p95 latency | ≤ 50 ms |
| Error rate | ≤ 1% |
| Consumer lag at end of run | ≤ 0 |
| Memory growth (soak mode) | < 10% |
| Goroutine growth (soak mode) | < 10% |

## Troubleshooting

**`cannot assign requested address` errors / high error rate**
The HTTP publisher must drain response bodies before closing them so connections are returned to the keep-alive pool. Without this, each request consumes a new ephemeral port; Linux's ~28 k-port range is exhausted after ~60 s. This is already fixed in the current codebase — if you see this error it means the publisher body-drain was reverted.

**Drain times out / `WaitForLag` hits 60 s**
`delivery_consumer_lag` is emitted only after the first `PollFetches` call returns records. If the metric is absent (returns NaN), `NaN <= 0` evaluates to `false` in Go/IEEE 754 and the drain loop spins until timeout. This is fixed — the collector now treats a missing lag metric as lag = 0.

**`delivery_consumer_lag` missing from `/metrics`**
The gauge is only emitted after the first `PollFetches` batch. It requires an explicit `Set()` call in the consumer loop; Prometheus does not auto-derive it from franz-go internals. Confirm the metric appears at `http://localhost:8082/metrics` a few seconds after a subscription starts consuming.

## Integration with Grafana

Two dashboards are provisioned automatically at `http://localhost:3000` (user: `admin`, password: `admin`):

- **Perf Run Overview** — throughput, p50/p95/p99 latency, error rate, consumer lag
- **Perf Deep Dive** — Go runtime metrics, allocation pressure, stage breakdown, latency distributions per service (select service via `$service` variable)

To annotate dashboards with run boundaries:

```bash
bash tests/perf/annotate-run.sh start <run-id> [scenario-name]
# ... run the test ...
bash tests/perf/annotate-run.sh stop <run-id>
```

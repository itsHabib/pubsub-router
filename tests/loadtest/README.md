# Load Test Suite

End-to-end load-testing tool for the pubsub-router system, measuring ingest throughput, delivery latency, backlog-drain speed, and long-run stability.

## Overview

The suite exercises four scenarios:

- **Publish-only** — hammer the ingest API and record throughput and p95 latency.
- **End-to-end (e2e)** — publish events and wait for them to be delivered to a fake gRPC receiver, measuring full-pipeline latency and consumer lag.
- **Backlog drain** — pre-fill a topic then measure how fast the delivery worker drains it.
- **Soak** (`--soak` on e2e mode) — long-running stability test that checks for memory and goroutine growth over time.

Results are written as a JSON file and evaluated against configurable pass/fail thresholds. The `loadgen` binary exits 0 on pass, 1 if any threshold is breached.

## Prerequisites

The full local stack must be running:

```bash
make up
```

This starts Kafka, admin, ingest, delivery, fake-receiver, Prometheus, and Grafana. Load tests run inside the Docker network — no host port mappings needed.

## Quick Start

```bash
# Sanity check — 30 s, 100 events/s (fastest, use this to verify the stack is healthy)
make loadtest-smoke

# Steady-state baseline — 5 m, 2000 events/s
make loadtest-steady

# Soak test — 30 m, 1000 events/s, memory/goroutine leak detection
make loadtest-soak

# All three sequentially (~36 m)
make loadtest-all
```

Each target builds the `loadgen` Docker image automatically before running.

## Make Targets

| Target | Scenario | Rate | Duration | Purpose |
|---|---|---|---|---|
| `make loadtest-smoke` | e2e | 100/s | 30 s | Quick pipeline sanity check |
| `make loadtest-steady` | e2e | 2 000/s | 5 m | Steady-state throughput + latency baseline |
| `make loadtest-soak` | e2e + soak | 1 000/s | 30 m | Memory/goroutine stability |
| `make loadtest-all` | all | — | ~36 m | Runs smoke → steady → soak sequentially |
| `make loadtest-build` | — | — | — | Build/rebuild the loadgen image only |

## Modes

| Mode | Flag | Description |
|---|---|---|
| `publish-only` | `--mode=publish-only` | Publish events at a fixed rate; record ingest throughput and latency only |
| `e2e` | `--mode=e2e` | Publish events and poll until all are delivered; measures end-to-end latency and consumer lag |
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
| `--receiver-grpc-addr` | `localhost:50051` | Fake receiver gRPC address (`grpc://` scheme added automatically) |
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

## Output / Results

Each run prints a summary to stdout and optionally writes a JSON result file:

```
=== Load Test Results ===
Verdict: PASS
Ingest:   117 events/s  p50=1.4ms  p95=2.6ms  p99=3.8ms  errors=0.03%
Delivery: p50=0ms  p95=0ms  p99=0ms  lag=0
Memory:   ingest=21MB  delivery=28MB
```

Full JSON schema:

```json
{
  "test_id": "c296fe7b-...",
  "mode": "e2e",
  "verdict": "PASS",
  "publish": {
    "attempted": 3501,
    "succeeded": 3500,
    "throughput_avg": 116.7,
    "latency_p50_ms": 1.4,
    "latency_p95_ms": 2.6,
    "error_rate_pct": 0.03
  },
  "delivery": {
    "total_delivered": 3500,
    "consumer_lag_final": 0,
    "latency_p95_ms": 0
  },
  "system": {
    "ingest_memory_mb": 21,
    "delivery_memory_mb": 28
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
| Ingest p95 latency | < 20 ms |
| Delivery p95 latency | < 50 ms |
| Error rate | < 1% |
| Consumer lag at end of run | ≤ 0 |
| Memory growth (soak mode) | < 10% |
| Goroutine growth (soak mode) | < 10% |

## Integration with Grafana

Two dashboards are provisioned automatically at `http://localhost:3000`:

- **Perf Run Overview** — throughput, p50/p95/p99 latency, error rate, consumer lag
- **Perf Deep Dive** — Go runtime metrics, allocation pressure, stage breakdown, latency distributions per service (select service via `$service` variable)

To annotate dashboards with run boundaries:

```bash
bash tests/perf/annotate-run.sh start <run-id> [scenario-name]
# ... run the test ...
bash tests/perf/annotate-run.sh stop <run-id>
```

# Load Test Suite

End-to-end load-testing tool for the pubsub-router system, measuring ingest throughput, delivery latency, backlog-drain speed, and long-run stability.

## Overview

The suite exercises three main scenarios:

- **Publish-only** — hammer the ingest API and record throughput and p95 latency.
- **End-to-end (e2e)** — publish events and wait for them to be delivered to a fake gRPC receiver, measuring full-pipeline latency and consumer lag.
- **Backlog drain** — pre-fill a topic then measure how fast the delivery worker drains it.
- **Soak** (`--soak` on e2e mode) — long-running stability test that checks for memory and goroutine growth over time.

Results are written as a JSON file and evaluated against configurable pass/fail thresholds.

## Prerequisites

- The full local stack must be running: `make up`
- Go 1.22+
- Build the `loadgen` binary:

```bash
go build -o tests/loadtest/bin/loadgen ./tests/loadtest/cmd/loadgen/
```

## Modes

| Mode | Flag | Description |
|---|---|---|
| `publish-only` | `--mode=publish-only` | Publish events at a fixed rate; record ingest throughput and latency only |
| `e2e` | `--mode=e2e` | Publish events and poll until all are delivered; measures end-to-end latency and consumer lag |
| `backlog-drain` | `--mode=backlog-drain` | Pre-publish a backlog then measure drain throughput |
| soak | `--mode=e2e --soak` | Like e2e but also tracks memory and goroutine growth across the run |

## Quick Start

```bash
# Build
go build -o tests/loadtest/bin/loadgen ./tests/loadtest/cmd/loadgen/

# Smoke test (30 s, 100 events/s, 1 subscription)
./tests/loadtest/bin/loadgen \
  --mode=e2e \
  --rate=100 \
  --duration=30s \
  --payload-size=256 \
  --subscriptions=1

# Or use the bundled script
bash tests/loadtest/scenarios/smoke.sh
```

## Flags Reference

| Flag | Default | Description |
|---|---|---|
| `--mode` | `publish-only` | Test mode: `publish-only`, `e2e`, or `backlog-drain` |
| `--ingest-url` | `http://localhost:8080` | Base URL of the ingest service |
| `--admin-url` | `http://localhost:9090` | Base URL of the admin service |
| `--receiver-url` | `http://localhost:7070` | Base URL of the fake receiver HTTP API |
| `--receiver-grpc-addr` | `localhost:7071` | gRPC address of the fake receiver |
| `--topic` | `loadtest` | Topic name to publish to |
| `--rate` | `1000` | Target publish rate in events/s |
| `--duration` | `60s` | How long to run (max `60m`) |
| `--payload-size` | `256` | Event payload size in bytes (max 900 KB) |
| `--key-cardinality` | `100` | Number of distinct partition keys to cycle through |
| `--concurrency` | `10` | Number of concurrent publisher goroutines (max 100) |
| `--subscriptions` | `1` | Number of subscriptions to create in e2e / backlog-drain modes |
| `--target-delay-ms` | `0` | Artificial delay the fake receiver adds to each event (ms) |
| `--target-fail-pct` | `0` | Percentage of events the fake receiver should reject (0–100) |
| `--warmup` | `5s` | Warmup period before metrics are recorded |
| `--output` | _(stdout)_ | Path to write JSON results file; omit for stdout |
| `--soak` | `false` | Enable soak mode: track memory/goroutine growth |
| `--setup` | `true` | Automatically create topic and subscriptions before the run |
| `--teardown` | `true` | Automatically delete topic and subscriptions after the run |

## Scenarios

Pre-built scripts live in `tests/loadtest/scenarios/`:

| Script | Mode | Rate | Duration | Purpose |
|---|---|---|---|---|
| `smoke.sh` | e2e | 100/s | 30 s | Quick sanity check — confirms the full pipeline is wired up |
| `steady.sh` | e2e | 2 000/s | 5 m | Steady-state baseline for throughput and latency |
| `soak.sh` | e2e + soak | 1 000/s | 30 m | Long-run stability: checks for memory/goroutine leaks |
| `all.sh` | — | — | ~36 m total | Builds `loadgen` then runs smoke → steady → soak sequentially |

Run a scenario from the repo root:

```bash
bash tests/loadtest/scenarios/smoke.sh
bash tests/loadtest/scenarios/all.sh
```

## Output / Results

Each run writes a JSON result file (default: stdout, or `--output=path/to/file.json`):

```json
{
  "pass": true,
  "run_id": "abc123",
  "mode": "e2e",
  "publish_stats": {
    "total_sent": 120000,
    "total_errors": 3,
    "throughput_per_sec": 2000.5,
    "error_rate_pct": 0.0025,
    "duration_sec": 60
  },
  "system_metrics": {
    "ingest_latency_p95_ms": 8.4,
    "delivery_latency_p95_ms": 22.1,
    "consumer_lag": {"sub-loadtest": 0},
    "memory_growth_pct": 1.2,
    "goroutine_growth_pct": 0.0
  },
  "failures": []
}
```

Result files are written to `tests/loadtest/results/` (ignored by `.gitignore`; only `.gitkeep` is tracked).

## Thresholds

Default pass/fail thresholds evaluated after each run:

| Metric | Default Threshold |
|---|---|
| Ingest throughput | ≥ configured `--rate` events/s |
| Ingest p95 latency | < 20 ms |
| Delivery p95 latency | < 50 ms |
| Error rate | < 1 % |
| Consumer lag at end of run | ≤ 0 messages |
| Memory growth (soak mode) | < 10 % |
| Goroutine growth (soak mode) | < 10 % |

The `loadgen` binary exits with code 1 if any threshold is breached. The full list of failures is included in the JSON output under `"failures"`.

## Integration with Grafana

Two dashboards are provisioned automatically when the stack starts:

- **Perf Run Overview** (`deployments/grafana/dashboards/pubsub-perf-overview.json`) — throughput, latency, error rate, and consumer lag in a single view.
- **Perf Deep Dive** (`deployments/grafana/dashboards/pubsub-perf-deepdive.json`) — Go runtime metrics, allocation pressure, stage breakdown, and latency distributions per service.

To annotate Grafana with load-test run boundaries, use the helper script:

```bash
# Before the run
bash tests/perf/annotate-run.sh start <run-id> [scenario-name]

# After the run
bash tests/perf/annotate-run.sh stop <run-id>
```

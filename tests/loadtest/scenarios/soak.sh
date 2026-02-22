#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
exec bin/loadgen \
  --mode=e2e \
  --rate=1000 \
  --duration=30m \
  --payload-size=1024 \
  --subscriptions=3 \
  --target-delay-ms=5 \
  --target-fail-pct=1 \
  --concurrency=20 \
  --warmup=30s \
  --soak=true \
  "$@"

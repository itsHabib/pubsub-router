#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
exec bin/loadgen \
  --mode=e2e \
  --rate=2000 \
  --duration=5m \
  --payload-size=1024 \
  --subscriptions=1 \
  --concurrency=20 \
  --warmup=15s \
  "$@"

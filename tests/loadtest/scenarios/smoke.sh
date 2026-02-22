#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
exec bin/loadgen \
  --mode=e2e \
  --rate=100 \
  --duration=30s \
  --payload-size=256 \
  --subscriptions=1 \
  --warmup=5s \
  "$@"

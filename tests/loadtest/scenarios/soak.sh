#!/usr/bin/env bash
set -euo pipefail
LOADGEN=$(command -v loadgen 2>/dev/null || echo "$(dirname "$0")/../bin/loadgen")
exec "$LOADGEN" \
  --mode=e2e \
  --ingest-url="${INGEST_URL:-http://localhost:8081}" \
  --delivery-url="${DELIVERY_URL:-http://localhost:8082}" \
  --admin-url="${ADMIN_URL:-http://localhost:8080}" \
  --receiver-url="${RECEIVER_URL:-http://localhost:50052}" \
  --receiver-grpc-addr="${RECEIVER_GRPC_ADDR:-localhost:50051}" \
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

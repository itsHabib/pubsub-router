#!/usr/bin/env bash
# Runs all scenarios sequentially. Stops on first failure.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# Build loadgen if not already on PATH
if ! command -v loadgen &>/dev/null; then
  echo "=== Building loadgen ==="
  cd "$SCRIPT_DIR/.."
  go build -o bin/loadgen ./cmd/loadgen/
fi

echo "=== S1: Smoke test ==="
bash "$SCRIPT_DIR/smoke.sh" --output="${OUTPUT_DIR:-/tmp}/smoke.json"

echo "=== S4: E2E steady-state ==="
bash "$SCRIPT_DIR/steady.sh" --output="${OUTPUT_DIR:-/tmp}/steady.json"

echo "=== S12: Soak (30 min) ==="
bash "$SCRIPT_DIR/soak.sh" --output="${OUTPUT_DIR:-/tmp}/soak.json"

echo "=== All scenarios complete ==="

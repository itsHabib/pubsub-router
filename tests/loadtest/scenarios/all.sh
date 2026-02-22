#!/usr/bin/env bash
# Runs all scenarios sequentially. Stops on first failure.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

echo "=== Building loadgen ==="
cd "$SCRIPT_DIR/../.."
go build -o bin/loadgen ./tests/loadtest/cmd/loadgen/

echo "=== S1: Smoke test ==="
bash "$SCRIPT_DIR/smoke.sh" --output=tests/loadtest/results/smoke.json

echo "=== S4: E2E steady-state ==="
bash "$SCRIPT_DIR/steady.sh" --output=tests/loadtest/results/steady.json

echo "=== S12: Soak (30 min) ==="
bash "$SCRIPT_DIR/soak.sh" --output=tests/loadtest/results/soak.json

echo "=== All scenarios complete ==="

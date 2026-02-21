#!/usr/bin/env bash
#
# run-e2e.sh — Build and run the full E2E suite entirely inside Docker.
# No host ports are required; all services communicate within the Docker network.
#
# Usage:
#   bash tests/e2e/run-e2e.sh
#
# To run a single test:
#   bash tests/e2e/run-e2e.sh -test.run TestGoldenPath
#
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
COMPOSE_FILE="$PROJECT_ROOT/deployments/docker-compose.yml"

cleanup() {
    echo "--- Tearing down E2E stack ---"
    docker compose -f "$COMPOSE_FILE" --profile e2e --profile e2e-run down -v 2>/dev/null || true
}
trap cleanup EXIT

echo "--- Building and starting E2E infrastructure ---"
docker compose -f "$COMPOSE_FILE" --profile e2e up -d --build --wait

echo "--- Running E2E tests inside Docker ---"
test_exit=0
docker compose -f "$COMPOSE_FILE" --profile e2e --profile e2e-run run --rm --build test-runner "$@" || test_exit=$?

if [ "$test_exit" -eq 0 ]; then
    echo "--- E2E tests PASSED ---"
else
    echo "--- E2E tests FAILED (exit code: $test_exit) ---"
fi

exit "$test_exit"

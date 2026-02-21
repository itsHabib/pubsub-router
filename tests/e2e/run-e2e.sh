#!/usr/bin/env bash
#
# run-e2e.sh — Bring up the E2E stack, run all E2E tests, tear down.
# Exit code reflects the test result (0 = pass, non-zero = fail).
#
# Usage:
#   bash tests/e2e/run-e2e.sh
#
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
COMPOSE_FILE="$PROJECT_ROOT/deployments/docker-compose.yml"
PROFILE="e2e"

cleanup() {
    echo "--- Tearing down E2E stack ---"
    docker compose -f "$COMPOSE_FILE" --profile "$PROFILE" down -v 2>/dev/null || true
}
trap cleanup EXIT

echo "--- Building and starting E2E stack ---"
docker compose -f "$COMPOSE_FILE" --profile "$PROFILE" up -d --build --wait

echo "--- Waiting for services to be healthy ---"
services=("admin:8080" "ingest:8081" "delivery:8082" "fake-receiver:50052")
for svc in "${services[@]}"; do
    name="${svc%%:*}"
    port="${svc##*:}"
    echo -n "  Waiting for $name (:$port)..."
    for i in $(seq 1 30); do
        if curl -sf "http://localhost:$port/healthz" > /dev/null 2>&1; then
            echo " ready"
            break
        fi
        if [ "$i" -eq 30 ]; then
            echo " FAILED (timeout after 30s)"
            echo "--- Service logs for $name ---"
            docker compose -f "$COMPOSE_FILE" --profile "$PROFILE" logs "$name" 2>/dev/null | tail -20
            exit 1
        fi
        sleep 1
    done
done

echo "--- Running E2E tests ---"
test_exit=0
(cd "$PROJECT_ROOT" && go test ./tests/e2e/... -tags=e2e -v -count=1 -timeout=300s) || test_exit=$?

if [ "$test_exit" -eq 0 ]; then
    echo "--- E2E tests PASSED ---"
else
    echo "--- E2E tests FAILED (exit code: $test_exit) ---"
fi

exit "$test_exit"

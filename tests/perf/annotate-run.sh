#!/usr/bin/env bash
# Usage:
#   annotate-run.sh start <run_id> [scenario]
#   annotate-run.sh stop <run_id>
#
# Creates/closes Grafana annotations for perf runs.
# Requires: curl, jq
# Grafana: http://localhost:3000 (admin:admin)

set -euo pipefail

GRAFANA_URL="${GRAFANA_URL:-http://localhost:3000}"
GRAFANA_USER="${GRAFANA_USER:-admin}"
GRAFANA_PASS="${GRAFANA_PASS:-admin}"
STATE_DIR="${TMPDIR:-/tmp}/.perf-annotations"

mkdir -p "$STATE_DIR"

cmd="${1:-}"
run_id="${2:-}"

if [[ -z "$cmd" || -z "$run_id" ]]; then
  echo "Usage: $0 start|stop <run_id> [scenario]" >&2
  exit 1
fi

case "$cmd" in
  start)
    scenario="${3:-unknown}"
    response=$(curl -sf -X POST \
      -H "Content-Type: application/json" \
      -u "$GRAFANA_USER:$GRAFANA_PASS" \
      -d "{\"text\": \"perf-run: $run_id ($scenario)\", \"tags\": [\"perf-run\", \"$scenario\"]}" \
      "$GRAFANA_URL/api/annotations")
    annotation_id=$(echo "$response" | jq -r '.id')
    echo "$annotation_id" > "$STATE_DIR/$run_id"
    echo "Started annotation $annotation_id for run $run_id (scenario: $scenario)"
    ;;
  stop)
    state_file="$STATE_DIR/$run_id"
    if [[ ! -f "$state_file" ]]; then
      echo "No annotation found for run $run_id (looked in $state_file)" >&2
      exit 1
    fi
    annotation_id=$(cat "$state_file")
    now_ms=$(date +%s000)
    curl -sf -X PATCH \
      -H "Content-Type: application/json" \
      -u "$GRAFANA_USER:$GRAFANA_PASS" \
      -d "{\"timeEnd\": $now_ms}" \
      "$GRAFANA_URL/api/annotations/$annotation_id" > /dev/null
    rm -f "$state_file"
    echo "Closed annotation $annotation_id for run $run_id"
    ;;
  *)
    echo "Unknown command: $cmd. Use start or stop." >&2
    exit 1
    ;;
esac

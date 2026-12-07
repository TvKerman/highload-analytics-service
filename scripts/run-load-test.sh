#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TARGET_RPS="${1:-1000}"
DURATION_SECONDS="${2:-300}"
TARGET_HOST="${TARGET_HOST:-http://localhost:8080}"
ANOMALY_RATE="${LOAD_ANOMALY_RATE:-0.02}"
LABEL="${LOAD_LABEL:-${TARGET_RPS}rps}"
OUTPUT_DIR="$ROOT_DIR/artifacts/load"
PREFIX="$OUTPUT_DIR/$LABEL"
MONITOR_PID=""

command -v locust >/dev/null || {
  echo "Locust is required: python3 -m pip install -r load/requirements.txt" >&2
  exit 1
}
mkdir -p "$OUTPUT_DIR"

cleanup() {
  if [[ -n "$MONITOR_PID" ]]; then
    kill "$MONITOR_PID" 2>/dev/null || true
    wait "$MONITOR_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT INT TERM

{
  printf 'started_utc=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf 'target_host=%s\n' "$TARGET_HOST"
  printf 'target_rps=%s\n' "$TARGET_RPS"
  printf 'duration_seconds=%s\n' "$DURATION_SECONDS"
  printf 'injected_anomaly_rate=%s\n' "$ANOMALY_RATE"
} > "$PREFIX-run.txt"

if command -v kubectl >/dev/null && kubectl --namespace highload get hpa highload-service >/dev/null 2>&1; then
  (
    while true; do
      printf '\n=== %s ===\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
      kubectl --namespace highload get hpa highload-service
      kubectl --namespace highload get pods -l app.kubernetes.io/name=highload-service --output wide
      sleep 5
    done
  ) > "$PREFIX-scaling.log" 2>&1 &
  MONITOR_PID="$!"
fi

LOAD_TARGET_RPS="$TARGET_RPS" \
LOAD_DURATION_SECONDS="$DURATION_SECONDS" \
LOAD_ANOMALY_RATE="$ANOMALY_RATE" \
locust --headless \
  --locustfile "$ROOT_DIR/load/locustfile.py" \
  --host "$TARGET_HOST" \
  --csv "$PREFIX" \
  --html "$PREFIX.html" \
  --logfile "$PREFIX.log"

printf '\nCompleted. Files with prefix: %s\n' "$PREFIX"

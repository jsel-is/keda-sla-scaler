#!/usr/bin/env bash
set -euo pipefail

NAMESPACE="${NAMESPACE:-ai-inference}"
CONCURRENCY="${CONCURRENCY:-16}"
DURATION_SECONDS="${DURATION_SECONDS:-600}"
SAMPLE_SECONDS="${SAMPLE_SECONDS:-5}"
LATENCY_TARGET_MS="${LATENCY_TARGET_MS:-450}"
QUEUE_TARGET="${QUEUE_TARGET:-25}"
RPS_TARGET="${RPS_TARGET:-10}"
SCALING_TARGET="${SCALING_TARGET:-100}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
LOCAL_DIR="${ROOT_DIR}/experiments/local-cpu"
RUN_ID="local-cpu-$(date -u +%Y%m%dT%H%M%SZ)"
OUT_DIR="${LOCAL_DIR}/results/${RUN_ID}"
CSV_PATH="${OUT_DIR}/timeseries.csv"

mkdir -p "${OUT_DIR}"

"${LOCAL_DIR}/scripts/run-load.sh"

kubectl -n "${NAMESPACE}" port-forward svc/prometheus 19090:9090 > "${OUT_DIR}/prometheus-port-forward.log" 2>&1 &
PORT_FORWARD_PID="$!"
trap 'kill "${PORT_FORWARD_PID}" >/dev/null 2>&1 || true' EXIT

sleep 3

python3 "${LOCAL_DIR}/scripts/collect_timeseries.py" \
  --namespace "${NAMESPACE}" \
  --duration-seconds "${DURATION_SECONDS}" \
  --sample-seconds "${SAMPLE_SECONDS}" \
  --out "${CSV_PATH}" \
  --scaling-target "${SCALING_TARGET}" \
  --latency-target-ms "${LATENCY_TARGET_MS}" \
  --queue-target "${QUEUE_TARGET}" \
  --rps-target "${RPS_TARGET}"

echo "Local CPU experiment complete."
echo "CSV: ${CSV_PATH}"

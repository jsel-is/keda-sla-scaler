#!/usr/bin/env bash
set -euo pipefail

NAMESPACE="${NAMESPACE:-ai-inference}"

kubectl -n "${NAMESPACE}" get pods -o wide
kubectl -n "${NAMESPACE}" get deploy
kubectl -n "${NAMESPACE}" get scaledobject,hpa
kubectl -n "${NAMESPACE}" get svc prometheus grafana inference-emulator keda-sla-inference-scaler

#!/usr/bin/env bash
set -euo pipefail

NAMESPACE="${NAMESPACE:-ai-inference}"
IMAGE="${IMAGE:-keda-sla-inference-scaler:dev}"
KIND_CLUSTER="${KIND_CLUSTER:-keda-sla-local}"
CREATE_KIND="${CREATE_KIND:-true}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
LOCAL_DIR="${ROOT_DIR}/experiments/local-cpu"

if [ "${CREATE_KIND}" = "true" ] && ! kind get clusters | grep -qx "${KIND_CLUSTER}"; then
  kind create cluster --name "${KIND_CLUSTER}"
fi

helm repo add kedacore https://kedacore.github.io/charts >/dev/null
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts >/dev/null
helm repo update >/dev/null

helm upgrade --install keda kedacore/keda \
  --namespace keda \
  --create-namespace \
  --wait

helm upgrade --install kube-state-metrics prometheus-community/kube-state-metrics \
  --namespace kube-system \
  --wait

docker build -t "${IMAGE}" "${ROOT_DIR}"
kind load docker-image "${IMAGE}" --name "${KIND_CLUSTER}"

kubectl apply -f "${LOCAL_DIR}/manifests/base/namespace.yaml"
kubectl -n "${NAMESPACE}" create configmap inference-emulator-code \
  --from-file=app.py="${LOCAL_DIR}/emulator/app.py" \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -f "${LOCAL_DIR}/manifests/monitoring/prometheus.yaml"
kubectl apply -f "${LOCAL_DIR}/manifests/monitoring/grafana.yaml"
kubectl apply -f "${LOCAL_DIR}/manifests/workloads/scaler.yaml"
kubectl -n "${NAMESPACE}" set image deployment/keda-sla-inference-scaler scaler="${IMAGE}"
kubectl apply -f "${LOCAL_DIR}/manifests/workloads/inference-emulator.yaml"
kubectl apply -f "${LOCAL_DIR}/manifests/workloads/scaledobject.yaml"

kubectl -n "${NAMESPACE}" rollout status deploy/prometheus --timeout=180s
kubectl -n "${NAMESPACE}" rollout status deploy/grafana --timeout=180s
kubectl -n "${NAMESPACE}" rollout status deploy/keda-sla-inference-scaler --timeout=180s
kubectl -n "${NAMESPACE}" rollout status deploy/inference-emulator --timeout=180s

echo "Local CPU synthetic accelerator experiment stack is ready."

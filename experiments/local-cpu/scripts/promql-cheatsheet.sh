#!/usr/bin/env bash
set -euo pipefail

cat <<'EOF'
Local CPU synthetic accelerator PromQL:

Scaler SLA pressure:
  keda_sla_inference_scaler_sla_pressure

p95 latency in ms:
  histogram_quantile(0.95, sum(rate(inference_request_duration_seconds_bucket{namespace="ai-inference",deployment="inference-emulator"}[2m])) by (le)) * 1000

Queue depth:
  max(inference_queue_depth{namespace="ai-inference",deployment="inference-emulator"})

Request rate:
  sum(rate(inference_requests_total{namespace="ai-inference",deployment="inference-emulator"}[1m]))

Replica count:
  kube_deployment_status_replicas{namespace="ai-inference",deployment="inference-emulator"}

Synthetic accelerator utilization:
  synthetic_accelerator_utilization_percent

Synthetic accelerator memory used in GiB:
  synthetic_accelerator_memory_used_bytes / 1024 / 1024 / 1024

Synthetic accelerator power:
  synthetic_accelerator_power_watts

Synthetic accelerator temperature:
  synthetic_accelerator_temperature_celsius

SLA violation ratio over 15m:
  avg_over_time((keda_sla_inference_scaler_sla_pressure > bool 100)[15m:])

Replica oscillation over 15m:
  changes(kube_deployment_status_replicas{namespace="ai-inference",deployment="inference-emulator"}[15m])
EOF

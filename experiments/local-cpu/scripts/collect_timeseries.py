#!/usr/bin/env python3
import argparse
import csv
import json
import subprocess
import time
import urllib.parse
import urllib.request


PROMETHEUS_URL = "http://127.0.0.1:19090"

PROMQL = {
    "sla_pressure": "keda_sla_inference_scaler_sla_pressure",
    "p95_latency_ms": 'histogram_quantile(0.95, sum(rate(inference_request_duration_seconds_bucket{namespace="ai-inference",deployment="inference-emulator"}[2m])) by (le)) * 1000',
    "queue_depth": 'max(inference_queue_depth{namespace="ai-inference",deployment="inference-emulator"})',
    "request_rate": 'sum(rate(inference_requests_total{namespace="ai-inference",deployment="inference-emulator"}[1m]))',
    "synthetic_accelerator_utilization_percent": "synthetic_accelerator_utilization_percent",
    "synthetic_accelerator_memory_used_bytes": "synthetic_accelerator_memory_used_bytes",
    "synthetic_accelerator_memory_total_bytes": "synthetic_accelerator_memory_total_bytes",
    "synthetic_accelerator_power_watts": "synthetic_accelerator_power_watts",
    "synthetic_accelerator_temperature_celsius": "synthetic_accelerator_temperature_celsius",
}

CSV_FIELDS = [
    "timestamp_unix",
    "scaled_replicas",
    "desired_replicas",
    "available_replicas",
    "ready_replicas",
    "hpa_current_replicas",
    "hpa_desired_replicas",
    "sla_pressure",
    "scaling_target",
    "latency_target_ms",
    "queue_target",
    "rps_target",
    "p95_latency_ms",
    "queue_depth",
    "request_rate",
    "synthetic_accelerator_utilization_percent",
    "synthetic_accelerator_memory_used_bytes",
    "synthetic_accelerator_memory_total_bytes",
    "synthetic_accelerator_power_watts",
    "synthetic_accelerator_temperature_celsius",
]


def kubectl_jsonpath(namespace, resource, name, jsonpath):
    command = [
        "kubectl",
        "-n",
        namespace,
        "get",
        resource,
        name,
        "-o",
        f"jsonpath={jsonpath}",
    ]
    try:
        value = subprocess.check_output(command, text=True, stderr=subprocess.DEVNULL).strip()
        return value if value else "0"
    except subprocess.CalledProcessError:
        return "0"


def query_prometheus(expr):
    params = urllib.parse.urlencode({"query": expr})
    try:
        with urllib.request.urlopen(f"{PROMETHEUS_URL}/api/v1/query?{params}", timeout=3) as response:
            payload = json.loads(response.read().decode("utf-8"))
    except Exception:
        return ""

    if payload.get("status") != "success":
        return ""
    result = payload.get("data", {}).get("result", [])
    if not result:
        return ""
    return result[0]["value"][1]


def sample(namespace, targets):
    desired = kubectl_jsonpath(namespace, "deployment", "inference-emulator", "{.spec.replicas}")
    row = {
        "timestamp_unix": str(int(time.time())),
        "scaled_replicas": desired,
        "desired_replicas": desired,
        "available_replicas": kubectl_jsonpath(namespace, "deployment", "inference-emulator", "{.status.availableReplicas}"),
        "ready_replicas": kubectl_jsonpath(namespace, "deployment", "inference-emulator", "{.status.readyReplicas}"),
        "hpa_current_replicas": kubectl_jsonpath(namespace, "hpa", "inference-emulator-sla-pressure", "{.status.currentReplicas}"),
        "hpa_desired_replicas": kubectl_jsonpath(namespace, "hpa", "inference-emulator-sla-pressure", "{.status.desiredReplicas}"),
        "scaling_target": targets.scaling_target,
        "latency_target_ms": targets.latency_target_ms,
        "queue_target": targets.queue_target,
        "rps_target": targets.rps_target,
    }
    for key, expr in PROMQL.items():
        row[key] = query_prometheus(expr)
    return row


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--namespace", default="ai-inference")
    parser.add_argument("--duration-seconds", type=int, default=600)
    parser.add_argument("--sample-seconds", type=int, default=5)
    parser.add_argument("--out", required=True)
    parser.add_argument("--scaling-target", default="100")
    parser.add_argument("--latency-target-ms", default="450")
    parser.add_argument("--queue-target", default="25")
    parser.add_argument("--rps-target", default="10")
    args = parser.parse_args()

    deadline = time.time() + args.duration_seconds
    with open(args.out, "w", newline="", encoding="utf-8") as output:
        writer = csv.DictWriter(output, fieldnames=CSV_FIELDS)
        writer.writeheader()
        while time.time() <= deadline:
            writer.writerow(sample(args.namespace, args))
            output.flush()
            time.sleep(args.sample_seconds)


if __name__ == "__main__":
    main()

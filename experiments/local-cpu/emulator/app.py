#!/usr/bin/env python3
import json
import math
import os
import random
import threading
import time
from collections import deque
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


LABELS = 'namespace="ai-inference",deployment="inference-emulator"'
BUCKETS = [0.05, 0.1, 0.15, 0.2, 0.25, 0.3, 0.4, 0.5, 0.75, 1.0, 1.5, 2.0, 3.0, 5.0, 10.0]


class State:
    def __init__(self):
        self.lock = threading.Lock()
        self.queue_depth = 0
        self.inflight = 0
        self.requests_total = 0
        self.duration_sum = 0.0
        self.duration_count = 0
        self.bucket_counts = {bucket: 0 for bucket in BUCKETS}
        self.request_timestamps = deque()
        self.recent_latencies = deque(maxlen=256)
        self.synthetic_utilization = 18.0
        self.synthetic_memory_used = 3.2 * 1024 * 1024 * 1024
        self.synthetic_memory_total = 8.0 * 1024 * 1024 * 1024
        self.synthetic_power_watts = 45.0
        self.synthetic_temperature_celsius = 42.0

    def observe_start(self):
        with self.lock:
            self.queue_depth += 1

    def observe_service_start(self):
        with self.lock:
            self.queue_depth = max(0, self.queue_depth - 1)
            self.inflight += 1

    def observe_complete(self, latency_seconds):
        with self.lock:
            self.inflight = max(0, self.inflight - 1)
            self.requests_total += 1
            self.duration_sum += latency_seconds
            self.duration_count += 1
            self.recent_latencies.append(latency_seconds)
            self.request_timestamps.append(time.time())
            for bucket in BUCKETS:
                if latency_seconds <= bucket:
                    self.bucket_counts[bucket] += 1
            self.update_synthetic_accelerator_locked()

    def update_synthetic_accelerator_locked(self):
        now = time.time()
        while self.request_timestamps and now - self.request_timestamps[0] > 30:
            self.request_timestamps.popleft()
        rps_30s = len(self.request_timestamps) / 30.0
        latency_ms = percentile(list(self.recent_latencies), 0.95) * 1000 if self.recent_latencies else 120.0

        target_util = 18.0 + 7.5 * rps_30s + 0.55 * self.queue_depth + 0.035 * latency_ms
        target_util += 6.0 * math.sin(now / 17.0) + random.uniform(-4.0, 4.0)
        self.synthetic_utilization = clamp(0.0, 100.0, 0.78 * self.synthetic_utilization + 0.22 * target_util)

        kv_cache_bytes = (self.queue_depth + self.inflight) * 96 * 1024 * 1024
        jitter = random.uniform(-64, 64) * 1024 * 1024
        self.synthetic_memory_used = clamp(
            2.8 * 1024 * 1024 * 1024,
            self.synthetic_memory_total,
            3.2 * 1024 * 1024 * 1024 + kv_cache_bytes + jitter,
        )
        self.synthetic_power_watts = 35.0 + 1.8 * self.synthetic_utilization + random.uniform(-3.0, 3.0)
        self.synthetic_temperature_celsius = clamp(35.0, 88.0, 38.0 + 0.36 * self.synthetic_utilization + random.uniform(-1.5, 1.5))

    def render_metrics(self):
        with self.lock:
            self.update_synthetic_accelerator_locked()
            lines = [
                "# HELP inference_queue_depth Current request backlog for the inference emulator.",
                "# TYPE inference_queue_depth gauge",
                f"inference_queue_depth{{{LABELS}}} {self.queue_depth}",
                "# HELP inference_requests_total Completed inference requests.",
                "# TYPE inference_requests_total counter",
                f"inference_requests_total{{{LABELS}}} {self.requests_total}",
                "# HELP inference_inflight_requests In-flight inference requests.",
                "# TYPE inference_inflight_requests gauge",
                f"inference_inflight_requests{{{LABELS}}} {self.inflight}",
                "# HELP synthetic_accelerator_utilization_percent Synthetic accelerator utilization correlated with workload pressure.",
                "# TYPE synthetic_accelerator_utilization_percent gauge",
                f"synthetic_accelerator_utilization_percent{{{LABELS},accelerator=\"synthetic-gpu-0\"}} {self.synthetic_utilization:.4f}",
                "# HELP synthetic_accelerator_memory_used_bytes Synthetic accelerator memory used.",
                "# TYPE synthetic_accelerator_memory_used_bytes gauge",
                f"synthetic_accelerator_memory_used_bytes{{{LABELS},accelerator=\"synthetic-gpu-0\"}} {self.synthetic_memory_used:.0f}",
                "# HELP synthetic_accelerator_memory_total_bytes Synthetic accelerator memory capacity.",
                "# TYPE synthetic_accelerator_memory_total_bytes gauge",
                f"synthetic_accelerator_memory_total_bytes{{{LABELS},accelerator=\"synthetic-gpu-0\"}} {self.synthetic_memory_total:.0f}",
                "# HELP synthetic_accelerator_power_watts Synthetic accelerator power draw.",
                "# TYPE synthetic_accelerator_power_watts gauge",
                f"synthetic_accelerator_power_watts{{{LABELS},accelerator=\"synthetic-gpu-0\"}} {self.synthetic_power_watts:.4f}",
                "# HELP synthetic_accelerator_temperature_celsius Synthetic accelerator temperature.",
                "# TYPE synthetic_accelerator_temperature_celsius gauge",
                f"synthetic_accelerator_temperature_celsius{{{LABELS},accelerator=\"synthetic-gpu-0\"}} {self.synthetic_temperature_celsius:.4f}",
                "# HELP inference_request_duration_seconds Inference emulator request latency histogram.",
                "# TYPE inference_request_duration_seconds histogram",
            ]
            for bucket in BUCKETS:
                lines.append(f'inference_request_duration_seconds_bucket{{{LABELS},le="{bucket:g}"}} {self.bucket_counts[bucket]}')
            lines.extend(
                [
                    f'inference_request_duration_seconds_bucket{{{LABELS},le="+Inf"}} {self.duration_count}',
                    f"inference_request_duration_seconds_sum{{{LABELS}}} {self.duration_sum:.6f}",
                    f"inference_request_duration_seconds_count{{{LABELS}}} {self.duration_count}",
                ]
            )
        return "\n".join(lines) + "\n"


def percentile(values, q):
    if not values:
        return 0.0
    ordered = sorted(values)
    index = min(len(ordered) - 1, max(0, int(math.ceil(q * len(ordered))) - 1))
    return ordered[index]


def clamp(low, high, value):
    return max(low, min(high, value))


STATE = State()


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/healthz":
            self.respond(200, "ok\n", "text/plain")
            return
        if self.path == "/metrics":
            self.respond(200, STATE.render_metrics(), "text/plain; version=0.0.4")
            return
        if self.path.startswith("/predict"):
            self.handle_predict()
            return
        self.respond(404, "not found\n", "text/plain")

    def do_POST(self):
        if self.path.startswith("/predict"):
            length = int(self.headers.get("Content-Length", "0"))
            if length:
                self.rfile.read(length)
            self.handle_predict()
            return
        self.respond(404, "not found\n", "text/plain")

    def handle_predict(self):
        STATE.observe_start()
        queued_at = time.time()
        queue_delay = random.uniform(0.005, 0.035) + min(0.35, STATE.queue_depth * 0.008)
        time.sleep(queue_delay)
        STATE.observe_service_start()

        token_count = int(os.getenv("SYNTHETIC_TOKENS", "96"))
        compute_seconds = random.uniform(0.045, 0.12) + token_count * random.uniform(0.0015, 0.0035)
        compute_seconds += min(0.45, STATE.inflight * 0.025)
        burn_cpu(compute_seconds)

        latency = time.time() - queued_at
        STATE.observe_complete(latency)
        body = json.dumps({"ok": True, "latency_seconds": latency}).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def respond(self, status, body, content_type):
        encoded = body.encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def log_message(self, fmt, *args):
        return


def burn_cpu(seconds):
    deadline = time.time() + seconds
    value = 1.001
    while time.time() < deadline:
        value = math.sqrt(value * value + 0.000001)


def main():
    port = int(os.getenv("PORT", "8000"))
    server = ThreadingHTTPServer(("0.0.0.0", port), Handler)
    server.serve_forever()


if __name__ == "__main__":
    main()

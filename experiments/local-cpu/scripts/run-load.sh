#!/usr/bin/env bash
set -euo pipefail

NAMESPACE="${NAMESPACE:-ai-inference}"
CONCURRENCY="${CONCURRENCY:-16}"
DURATION_SECONDS="${DURATION_SECONDS:-600}"
LEIBNIZ_ITERATIONS="${LEIBNIZ_ITERATIONS:-250000}"
BASE_ARRIVAL_RATE="${BASE_ARRIVAL_RATE:-0.6}"
BURST_ARRIVAL_RATE="${BURST_ARRIVAL_RATE:-2.5}"
BURST_PROBABILITY="${BURST_PROBABILITY:-0.12}"
BURST_MIN_SECONDS="${BURST_MIN_SECONDS:-5}"
BURST_MAX_SECONDS="${BURST_MAX_SECONDS:-20}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
LOCAL_DIR="${ROOT_DIR}/experiments/local-cpu"
TMP_MANIFEST="$(mktemp)"
trap 'rm -f "${TMP_MANIFEST}"' EXIT

cat > "${TMP_MANIFEST}" <<YAML
apiVersion: v1
kind: ConfigMap
metadata:
  name: local-cpu-load
  namespace: ${NAMESPACE}
data:
  load.py: |
    import json
    import os
    import random
    import threading
    import time
    import urllib.request

    target_url = os.getenv("TARGET_URL", "http://inference-emulator.ai-inference.svc.cluster.local:8000/predict")
    concurrency = int(os.getenv("CONCURRENCY", "16"))
    duration_seconds = int(os.getenv("DURATION_SECONDS", "600"))
    leibniz_iterations = int(os.getenv("LEIBNIZ_ITERATIONS", "250000"))
    base_arrival_rate = float(os.getenv("BASE_ARRIVAL_RATE", "0.6"))
    burst_arrival_rate = float(os.getenv("BURST_ARRIVAL_RATE", "2.5"))
    burst_probability = float(os.getenv("BURST_PROBABILITY", "0.12"))
    burst_min_seconds = float(os.getenv("BURST_MIN_SECONDS", "5"))
    burst_max_seconds = float(os.getenv("BURST_MAX_SECONDS", "20"))
    deadline = time.time() + duration_seconds

    def leibniz_pi(iterations):
      total = 0.0
      sign = 1.0
      for i in range(iterations):
        total += sign / (2 * i + 1)
        sign = -sign
      return 4.0 * total

    def worker(worker_id):
      sent = 0
      errors = 0
      burst_until = 0.0
      while time.time() < deadline:
        now = time.time()
        if now >= burst_until and random.random() < burst_probability:
          burst_until = now + random.uniform(burst_min_seconds, burst_max_seconds)

        active_rate = burst_arrival_rate if time.time() < burst_until else base_arrival_rate
        time.sleep(random.expovariate(max(active_rate, 0.0001)))

        started = time.time()
        pi_estimate = leibniz_pi(leibniz_iterations)
        try:
          with urllib.request.urlopen(target_url, timeout=30) as response:
            response.read()
          sent += 1
          status = "ok"
        except Exception as exc:
          errors += 1
          status = f"error: {exc}"
        print(json.dumps({
          "worker": worker_id,
          "status": status,
          "sent": sent,
          "errors": errors,
          "arrival_mode": "burst" if time.time() < burst_until else "base",
          "arrival_rate": active_rate,
          "pi_estimate": pi_estimate,
          "loop_seconds": time.time() - started
        }), flush=True)

    threads = [threading.Thread(target=worker, args=(idx,)) for idx in range(concurrency)]
    for thread in threads:
      thread.start()
    for thread in threads:
      thread.join()
---
apiVersion: batch/v1
kind: Job
metadata:
  name: local-cpu-load
  namespace: ${NAMESPACE}
  labels:
    app.kubernetes.io/name: local-cpu-load
spec:
  backoffLimit: 0
  template:
    metadata:
      labels:
        app.kubernetes.io/name: local-cpu-load
    spec:
      restartPolicy: Never
      containers:
        - name: leibniz-load
          image: python:3.12-slim
          imagePullPolicy: IfNotPresent
          command:
            - python
            - /app/load.py
          env:
            - name: TARGET_URL
              value: http://inference-emulator.${NAMESPACE}.svc.cluster.local:8000/predict
            - name: CONCURRENCY
              value: "${CONCURRENCY}"
            - name: DURATION_SECONDS
              value: "${DURATION_SECONDS}"
            - name: LEIBNIZ_ITERATIONS
              value: "${LEIBNIZ_ITERATIONS}"
            - name: BASE_ARRIVAL_RATE
              value: "${BASE_ARRIVAL_RATE}"
            - name: BURST_ARRIVAL_RATE
              value: "${BURST_ARRIVAL_RATE}"
            - name: BURST_PROBABILITY
              value: "${BURST_PROBABILITY}"
            - name: BURST_MIN_SECONDS
              value: "${BURST_MIN_SECONDS}"
            - name: BURST_MAX_SECONDS
              value: "${BURST_MAX_SECONDS}"
          volumeMounts:
            - name: load-script
              mountPath: /app
              readOnly: true
          resources:
            requests:
              cpu: 100m
              memory: 64Mi
            limits:
              cpu: "1"
              memory: 256Mi
      volumes:
        - name: load-script
          configMap:
            name: local-cpu-load
YAML

kubectl -n "${NAMESPACE}" delete job local-cpu-load --ignore-not-found
kubectl -n "${NAMESPACE}" delete configmap local-cpu-load --ignore-not-found
kubectl apply -f "${TMP_MANIFEST}"

echo "Started stochastic local CPU load: concurrency=${CONCURRENCY}, duration=${DURATION_SECONDS}s, leibniz_iterations=${LEIBNIZ_ITERATIONS}"
echo "Arrival model: base_rate=${BASE_ARRIVAL_RATE}/worker/s, burst_rate=${BURST_ARRIVAL_RATE}/worker/s, burst_probability=${BURST_PROBABILITY}"
echo "Logs:"
echo "  kubectl -n ${NAMESPACE} logs job/local-cpu-load -f"

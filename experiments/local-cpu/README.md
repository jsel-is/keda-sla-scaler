# Local CPU Accelerator-State Experiment

This experiment runs on any local Kubernetes cluster without NVIDIA CUDA. It uses real Kubernetes pods and real HTTP request traffic, while exposing generated accelerator-state telemetry that is correlated with workload pressure.

The goal is to validate the autoscaling control loop in a local, executable environment between the KWOK emulation layer and the optional real GPU vLLM layer.

## What Runs

- A real Python inference emulator Deployment.
- Prometheus and Grafana.
- The Go KEDA external scaler.
- A KEDA `ScaledObject` targeting the emulator.
- A Python stochastic load-generator Job.
- Accelerator metrics exported by the emulator.

## Architecture

```mermaid
flowchart LR
  load[Stochastic Python load Job] --> svc[Inference Emulator Service]
  svc --> pods[Real CPU Emulator Pods]
  pods --> metrics[/metrics endpoint]
  metrics --> prom[Prometheus]
  scaler[SLA External Scaler] -->|PromQL| prom
  keda[KEDA] -->|gRPC| scaler
  keda --> hpa[HPA]
  hpa --> pods
  prom --> grafana[Grafana]
```

## Accelerator-State Metrics

The emulator exports:

- `synthetic_accelerator_utilization_percent`
- `synthetic_accelerator_memory_used_bytes`
- `synthetic_accelerator_memory_total_bytes`
- `synthetic_accelerator_power_watts`
- `synthetic_accelerator_temperature_celsius`

These metrics are computed from request rate, queue depth, in-flight requests, and p95 latency. They are intended to emulate accelerator-state indicators for local experiments. The SLA scaler currently uses latency, queue depth, and request rate, while generated accelerator-state telemetry is observed as a correlated system metric.

## Run Locally

From the repository root:

```bash
make local-cpu-setup
```

Check status:

```bash
make local-cpu-status
```

Start load:

```bash
make local-cpu-load CONCURRENCY=16 EXPERIMENT_DURATION=600 LEIBNIZ_ITERATIONS=250000 BASE_ARRIVAL_RATE=0.6 BURST_ARRIVAL_RATE=2.5 BURST_PROBABILITY=0.12
```

Run a full experiment and save a CSV time series:

```bash
make local-cpu-run CONCURRENCY=16 EXPERIMENT_DURATION=600 SAMPLE_SECONDS=5 LEIBNIZ_ITERATIONS=250000 BASE_ARRIVAL_RATE=0.6 BURST_ARRIVAL_RATE=2.5 BURST_PROBABILITY=0.12
```

The load generator runs in a `python:3.12-slim` Kubernetes Job. Each worker samples exponentially distributed inter-arrival delays, occasionally enters a burst state with a higher arrival rate, computes a Leibniz-series approximation of pi, and then sends a request to `/predict`. This creates stochastic HTTP arrivals, CPU pressure in the load pod, and request pressure on the inference emulator.

## Stochastic Load Model

The local load generator models user arrivals as a stochastic process rather than a fixed request loop. Each worker thread alternates between a base state and a burst state.

In the base state, the time between two request attempts is sampled from an exponential distribution:

```text
inter_arrival_time ~ Exp(BASE_ARRIVAL_RATE)
```

During a burst state, the worker uses a larger arrival-rate parameter:

```text
inter_arrival_time ~ Exp(BURST_ARRIVAL_RATE)
```

At the beginning of each request cycle, a worker that is not already in a burst state enters a burst with probability:

```text
BURST_PROBABILITY
```

If a burst is activated, its duration is sampled uniformly:

```text
burst_duration ~ Uniform(BURST_MIN_SECONDS, BURST_MAX_SECONDS)
```

Therefore, the aggregate traffic pattern is produced by the superposition of multiple independent workers, each generating requests with stochastic inter-arrival delays and occasional high-rate burst periods. This creates non-deterministic request arrivals while preserving reproducibility at the experiment-configuration level.

Before sending each HTTP request, the worker computes a Leibniz-series approximation of pi:

```text
pi ~= 4 * (1 - 1/3 + 1/5 - 1/7 + ...)
```

The number of terms is controlled by `LEIBNIZ_ITERATIONS`. This adds configurable CPU pressure to the load-generator pod while the HTTP requests create queueing and latency pressure on the inference emulator.

The main stochastic load parameters are:

- `BASE_ARRIVAL_RATE`: per-worker request rate during normal periods.
- `BURST_ARRIVAL_RATE`: per-worker request rate during burst periods.
- `BURST_PROBABILITY`: probability that a worker enters a burst state at a request cycle.
- `BURST_MIN_SECONDS`: minimum sampled burst duration.
- `BURST_MAX_SECONDS`: maximum sampled burst duration.
- `CONCURRENCY`: number of independent worker threads.
- `LEIBNIZ_ITERATIONS`: CPU work per request cycle.

The CSV is written to:

```text
experiments/local-cpu/results/<run-id>/timeseries.csv
```

The CSV includes:

- timestamp
- scaled, desired, available, ready, and HPA replicas
- SLA pressure and scaling target
- latency, queue, and RPS targets
- measured p95 latency, queue depth, and request rate
- accelerator-state utilization, memory, power, and temperature

Watch autoscaling:

```bash
kubectl -n ai-inference get hpa inference-emulator-sla-pressure -w
kubectl -n ai-inference get deploy inference-emulator -w
kubectl -n ai-inference logs deploy/keda-sla-inference-scaler -f
```

Open Prometheus:

```bash
make local-cpu-port-forward-prometheus
```

Then visit `http://localhost:9090`.

Open Grafana:

```bash
make local-cpu-port-forward-grafana
```

Then visit `http://localhost:3000`.

Destroy the local cluster:

```bash
make local-cpu-clean
```

## PromQL

Print useful queries:

```bash
make local-cpu-promql
```

SLA pressure:

```promql
keda_sla_inference_scaler_sla_pressure
```

p95 latency:

```promql
histogram_quantile(0.95, sum(rate(inference_request_duration_seconds_bucket{namespace="ai-inference",deployment="inference-emulator"}[2m])) by (le)) * 1000
```

Queue depth:

```promql
max(inference_queue_depth{namespace="ai-inference",deployment="inference-emulator"})
```

Request rate:

```promql
sum(rate(inference_requests_total{namespace="ai-inference",deployment="inference-emulator"}[1m]))
```

Accelerator-state utilization:

```promql
synthetic_accelerator_utilization_percent
```

Replica count:

```promql
kube_deployment_status_replicas{namespace="ai-inference",deployment="inference-emulator"}
```

## Experiment Methodology

Use this local experiment to collect:

- SLA pressure over time.
- p95 latency, queue depth, and RPS.
- accelerator-state utilization, memory, power, and temperature.
- desired and current replicas.
- scale-out delay after SLA pressure crosses 100.
- replica oscillation count.

Recommended local runs:

```bash
make local-cpu-run CONCURRENCY=8 EXPERIMENT_DURATION=300 SAMPLE_SECONDS=5 LEIBNIZ_ITERATIONS=150000 BASE_ARRIVAL_RATE=0.4 BURST_ARRIVAL_RATE=1.5
make local-cpu-run CONCURRENCY=16 EXPERIMENT_DURATION=600 SAMPLE_SECONDS=5 LEIBNIZ_ITERATIONS=250000 BASE_ARRIVAL_RATE=0.6 BURST_ARRIVAL_RATE=2.5
make local-cpu-run CONCURRENCY=32 EXPERIMENT_DURATION=600 SAMPLE_SECONDS=5 LEIBNIZ_ITERATIONS=250000 BASE_ARRIVAL_RATE=0.8 BURST_ARRIVAL_RATE=3.0
```

For the paper, describe this layer as:

> a local Kubernetes validation environment where inference pods execute real request-handling and CPU work, while accelerator telemetry is generated from workload intensity to emulate GPU-like utilization dynamics on hardware without CUDA support.

This should be presented as a local validation layer, not as a replacement for real GPU measurements.

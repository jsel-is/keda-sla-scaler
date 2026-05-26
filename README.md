# KEDA SLA Scaler

KEDA SLA Scaler is a local Kubernetes experiment for evaluating SLA-aware autoscaling of inference-style services. It implements a Go-based KEDA external scaler that queries Prometheus, computes an SLA metric from p95 latency, queue depth and request throughput, and exposes that metric to KEDA for Horizontal Pod Autoscaler control.


## What This Project Runs

- A Go KEDA external scaler using the KEDA gRPC external scaler interface.
- A local kind Kubernetes cluster with KEDA, Prometheus, and Grafana.
- A Python inference emulator that handles real HTTP requests.
- A stochastic Python load generator.
- CSV time-series collection for experiment analysis.

## Local Experiment

The local experiment runs real Kubernetes pods HTTP request traffic. The inference emulator performs CPU work, exposes latency and queue metrics and publishes generated accelerator-state metrics such as utilization, memory, power and temperature. The load generator uses stochastic HTTP arrivals. Each worker samples exponentially distributed inter-arrival times during normal operation and may enter a burst state with a higher request rate. Before sending each request, the worker computes a Leibniz-series approximation of pi, creating configurable CPU work in the load-generator pod.

## Quick Start

Create the local cluster and deploy the stack:

```bash
make local-cpu-setup
```

Check status:

```bash
make local-cpu-status
```

Run an experiment and save CSV time-series data:

```bash
make local-cpu-run CONCURRENCY=16 EXPERIMENT_DURATION=600 SAMPLE_SECONDS=5 LEIBNIZ_ITERATIONS=250000 BASE_ARRIVAL_RATE=0.6 BURST_ARRIVAL_RATE=2.5 BURST_PROBABILITY=0.2
```

Results are saved under:

```text
experiments/local-cpu/results/<run-id>/timeseries.csv
```

## Observability

Prometheus:

```bash
make local-cpu-port-forward-prometheus
```

Grafana:

```bash
make local-cpu-port-forward-grafana
```

Useful PromQL:

```bash
make local-cpu-promql
```


APP := keda-sla-inference-scaler
IMAGE ?= $(APP):dev
NAMESPACE ?= ai-inference
LOCAL_CPU_CLUSTER ?= keda-sla-local
EXPERIMENT_DURATION ?= 600
SAMPLE_SECONDS ?= 5
CONCURRENCY ?= 16
LEIBNIZ_ITERATIONS ?= 250000
BASE_ARRIVAL_RATE ?= 0.6
BURST_ARRIVAL_RATE ?= 2.5
BURST_PROBABILITY ?= 0.12
BURST_MIN_SECONDS ?= 5
BURST_MAX_SECONDS ?= 20

.PHONY: build test docker-build local-cpu-setup local-cpu-status local-cpu-load local-cpu-run local-cpu-promql local-cpu-port-forward-prometheus local-cpu-port-forward-grafana local-cpu-clean

build:
	go build ./cmd/scaler

test:
	go test ./...

docker-build:
	docker build -t $(IMAGE) .

local-cpu-setup:
	KIND_CLUSTER=$(LOCAL_CPU_CLUSTER) IMAGE=$(IMAGE) NAMESPACE=$(NAMESPACE) ./experiments/local-cpu/scripts/setup.sh

local-cpu-status:
	NAMESPACE=$(NAMESPACE) ./experiments/local-cpu/scripts/status.sh

local-cpu-load:
	NAMESPACE=$(NAMESPACE) CONCURRENCY=$(CONCURRENCY) DURATION_SECONDS=$(EXPERIMENT_DURATION) LEIBNIZ_ITERATIONS=$(LEIBNIZ_ITERATIONS) BASE_ARRIVAL_RATE=$(BASE_ARRIVAL_RATE) BURST_ARRIVAL_RATE=$(BURST_ARRIVAL_RATE) BURST_PROBABILITY=$(BURST_PROBABILITY) BURST_MIN_SECONDS=$(BURST_MIN_SECONDS) BURST_MAX_SECONDS=$(BURST_MAX_SECONDS) ./experiments/local-cpu/scripts/run-load.sh

local-cpu-run:
	NAMESPACE=$(NAMESPACE) CONCURRENCY=$(CONCURRENCY) DURATION_SECONDS=$(EXPERIMENT_DURATION) SAMPLE_SECONDS=$(SAMPLE_SECONDS) LEIBNIZ_ITERATIONS=$(LEIBNIZ_ITERATIONS) BASE_ARRIVAL_RATE=$(BASE_ARRIVAL_RATE) BURST_ARRIVAL_RATE=$(BURST_ARRIVAL_RATE) BURST_PROBABILITY=$(BURST_PROBABILITY) BURST_MIN_SECONDS=$(BURST_MIN_SECONDS) BURST_MAX_SECONDS=$(BURST_MAX_SECONDS) ./experiments/local-cpu/scripts/run-experiment.sh

local-cpu-promql:
	./experiments/local-cpu/scripts/promql-cheatsheet.sh

local-cpu-port-forward-prometheus:
	kubectl -n $(NAMESPACE) port-forward svc/prometheus 9090:9090

local-cpu-port-forward-grafana:
	kubectl -n $(NAMESPACE) port-forward svc/grafana 3000:3000

local-cpu-clean:
	kind delete cluster --name $(LOCAL_CPU_CLUSTER)

package scaler

import "github.com/prometheus/client_golang/prometheus"

var (
	slaPressureGauge = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "keda_sla_inference_scaler",
			Name:      "sla_pressure",
			Help:      "Last computed SLA pressure score. KEDA target is 100.",
		},
		[]string{"namespace", "scaled_object", "metric"},
	)

	latencyGauge = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "keda_sla_inference_scaler",
			Name:      "p95_latency_ms",
			Help:      "Last observed p95 request latency in milliseconds.",
		},
		[]string{"namespace", "scaled_object"},
	)

	queueDepthGauge = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "keda_sla_inference_scaler",
			Name:      "queue_depth",
			Help:      "Last observed inference request queue depth.",
		},
		[]string{"namespace", "scaled_object"},
	)

	rpsGauge = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "keda_sla_inference_scaler",
			Name:      "request_rate",
			Help:      "Last observed inference request rate in requests per second.",
		},
		[]string{"namespace", "scaled_object"},
	)

	prometheusQueryErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "keda_sla_inference_scaler",
			Name:      "prometheus_query_errors_total",
			Help:      "Total Prometheus query failures by source metric.",
		},
		[]string{"query"},
	)
)

// RegisterMetrics registers scaler-owned metrics. It is intentionally separate
// from init() so embedders and tests can control their Prometheus registry.
func RegisterMetrics(registry *prometheus.Registry) {
	registry.MustRegister(
		slaPressureGauge,
		latencyGauge,
		queueDepthGauge,
		rpsGauge,
		prometheusQueryErrors,
	)
}

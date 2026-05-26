package scaler

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	externalscaler "github.com/kedacore/keda/v2/pkg/scalers/externalscaler"

	"github.com/example/keda-sla-inference-scaler/internal/config"
	prom "github.com/example/keda-sla-inference-scaler/internal/prometheus"
)

const streamPollInterval = 10 * time.Second

type Server struct {
	externalscaler.UnimplementedExternalScalerServer

	prometheus prom.Queryer
	logger     *slog.Logger
}

func NewServer(prometheus prom.Queryer, logger *slog.Logger) *Server {
	return &Server{
		prometheus: prometheus,
		logger:     logger,
	}
}

func (s *Server) GetMetricSpec(_ context.Context, ref *externalscaler.ScaledObjectRef) (*externalscaler.GetMetricSpecResponse, error) {
	metadata := ref.GetScalerMetadata()
	metricName := config.StringFromMetadata(metadata, "metricName", config.DefaultMetricName)
	targetSize, err := config.Int64FromMetadata(metadata, "scalingTarget", config.DefaultScaleTarget)
	if err != nil {
		return nil, err
	}
	if targetSize <= 0 {
		return nil, fmt.Errorf("scalingTarget must be positive")
	}

	return &externalscaler.GetMetricSpecResponse{
		MetricSpecs: []*externalscaler.MetricSpec{
			{
				MetricName: metricName,
				TargetSize: targetSize,
			},
		},
	}, nil
}

func (s *Server) GetMetrics(ctx context.Context, request *externalscaler.GetMetricsRequest) (*externalscaler.GetMetricsResponse, error) {
	workload, err := workloadFromRequest(request)
	if err != nil {
		return nil, err
	}

	snapshot, err := s.snapshot(ctx, workload)
	if err != nil {
		return nil, err
	}
	s.recordSnapshot(workload, snapshot)

	s.logger.Info("computed sla pressure",
		"namespace", workload.Namespace,
		"scaled_object", workload.ScaledObjectName,
		"metric", workload.MetricName,
		"p95_latency_ms", snapshot.P95LatencyMS,
		"queue_depth", snapshot.QueueDepth,
		"request_rate", snapshot.RequestRate,
		"sla_pressure", snapshot.SLAPressure,
		"scaled_metric", snapshot.ScaledMetric,
	)

	return &externalscaler.GetMetricsResponse{
		MetricValues: []*externalscaler.MetricValue{
			{
				MetricName:  workload.MetricName,
				MetricValue: int64(math.Round(snapshot.ScaledMetric)),
			},
		},
	}, nil
}

func (s *Server) IsActive(ctx context.Context, ref *externalscaler.ScaledObjectRef) (*externalscaler.IsActiveResponse, error) {
	workload, err := workloadFromRef(ref)
	if err != nil {
		return nil, err
	}

	snapshot, err := s.snapshot(ctx, workload)
	if err != nil {
		return nil, err
	}
	s.recordSnapshot(workload, snapshot)

	return &externalscaler.IsActiveResponse{
		Result: snapshot.ScaledMetric > workload.ActivationThreshold,
	}, nil
}

func (s *Server) StreamIsActive(ref *externalscaler.ScaledObjectRef, stream externalscaler.ExternalScaler_StreamIsActiveServer) error {
	ticker := time.NewTicker(streamPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-ticker.C:
			active, err := s.IsActive(stream.Context(), ref)
			if err != nil {
				s.logger.Warn("stream isActive poll failed", "error", err)
				continue
			}
			if err := stream.Send(active); err != nil {
				return err
			}
		}
	}
}

type workloadConfig struct {
	Namespace           string
	ScaledObjectName    string
	MetricName          string
	LatencyQuery        string
	QueueDepthQuery     string
	RequestRateQuery    string
	LatencyTargetMS     float64
	QueueTarget         float64
	RPSTarget           float64
	ActivationThreshold float64
}

type Snapshot struct {
	P95LatencyMS float64
	QueueDepth   float64
	RequestRate  float64
	SLAPressure  float64
	ScaledMetric float64
}

func (s *Server) snapshot(ctx context.Context, workload workloadConfig) (Snapshot, error) {
	latency, err := s.query(ctx, "latency", workload.LatencyQuery)
	if err != nil {
		return Snapshot{}, err
	}

	queueDepth, err := s.query(ctx, "queue_depth", workload.QueueDepthQuery)
	if err != nil {
		return Snapshot{}, err
	}

	requestRate, err := s.query(ctx, "request_rate", workload.RequestRateQuery)
	if err != nil {
		return Snapshot{}, err
	}

	pressure := computeSLAPressure(latency, workload.LatencyTargetMS, queueDepth, workload.QueueTarget, requestRate, workload.RPSTarget)
	return Snapshot{
		P95LatencyMS: latency,
		QueueDepth:   queueDepth,
		RequestRate:  requestRate,
		SLAPressure:  pressure,
		ScaledMetric: pressure * 100,
	}, nil
}

func (s *Server) query(ctx context.Context, name, query string) (float64, error) {
	value, err := s.prometheus.QueryScalar(ctx, query)
	if err != nil {
		prometheusQueryErrors.WithLabelValues(name).Inc()
		return 0, fmt.Errorf("query %s: %w", name, err)
	}
	if value < 0 {
		return 0, nil
	}
	return value, nil
}

func computeSLAPressure(latency, latencyTarget, queueDepth, queueTarget, requestRate, rpsTarget float64) float64 {
	return 0.6*(latency/latencyTarget) +
		0.3*(queueDepth/queueTarget) +
		0.1*(requestRate/rpsTarget)
}

func (s *Server) recordSnapshot(workload workloadConfig, snapshot Snapshot) {
	latencyGauge.WithLabelValues(workload.Namespace, workload.ScaledObjectName).Set(snapshot.P95LatencyMS)
	queueDepthGauge.WithLabelValues(workload.Namespace, workload.ScaledObjectName).Set(snapshot.QueueDepth)
	rpsGauge.WithLabelValues(workload.Namespace, workload.ScaledObjectName).Set(snapshot.RequestRate)
	slaPressureGauge.WithLabelValues(workload.Namespace, workload.ScaledObjectName, workload.MetricName).Set(snapshot.ScaledMetric)
}

func workloadFromRequest(request *externalscaler.GetMetricsRequest) (workloadConfig, error) {
	ref := request.GetScaledObjectRef()
	workload, err := workloadFromMetadata(ref.GetScalerMetadata())
	if err != nil {
		return workloadConfig{}, err
	}

	workload.Namespace = ref.GetNamespace()
	workload.ScaledObjectName = ref.GetName()
	if request.GetMetricName() != "" {
		workload.MetricName = request.GetMetricName()
	}
	return workload, nil
}

func workloadFromRef(ref *externalscaler.ScaledObjectRef) (workloadConfig, error) {
	workload, err := workloadFromMetadata(ref.GetScalerMetadata())
	if err != nil {
		return workloadConfig{}, err
	}

	workload.Namespace = ref.GetNamespace()
	workload.ScaledObjectName = ref.GetName()
	return workload, nil
}

func workloadFromMetadata(metadata map[string]string) (workloadConfig, error) {
	latencyTarget, err := config.FloatFromMetadata(metadata, "latencyTargetMs", config.DefaultLatencyTargetMS)
	if err != nil {
		return workloadConfig{}, err
	}
	queueTarget, err := config.FloatFromMetadata(metadata, "queueTarget", config.DefaultQueueTarget)
	if err != nil {
		return workloadConfig{}, err
	}
	rpsTarget, err := config.FloatFromMetadata(metadata, "rpsTarget", config.DefaultRPSTarget)
	if err != nil {
		return workloadConfig{}, err
	}
	activationThreshold, err := config.FloatFromMetadata(metadata, "activationThreshold", config.DefaultActivationTarget)
	if err != nil {
		return workloadConfig{}, err
	}

	if latencyTarget <= 0 || queueTarget <= 0 || rpsTarget <= 0 {
		return workloadConfig{}, fmt.Errorf("latencyTargetMs, queueTarget, and rpsTarget must be positive")
	}

	return workloadConfig{
		MetricName:          config.StringFromMetadata(metadata, "metricName", config.DefaultMetricName),
		LatencyQuery:        config.StringFromMetadata(metadata, "latencyQuery", `histogram_quantile(0.95, sum(rate(inference_request_duration_seconds_bucket[2m])) by (le)) * 1000`),
		QueueDepthQuery:     config.StringFromMetadata(metadata, "queueDepthQuery", `max(inference_queue_depth)`),
		RequestRateQuery:    config.StringFromMetadata(metadata, "requestRateQuery", `sum(rate(inference_requests_total[1m]))`),
		LatencyTargetMS:     latencyTarget,
		QueueTarget:         queueTarget,
		RPSTarget:           rpsTarget,
		ActivationThreshold: activationThreshold,
	}, nil
}

package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

const (
	DefaultGRPCAddr         = ":9090"
	DefaultHTTPAddr         = ":8080"
	DefaultPrometheusURL    = "http://prometheus.default.svc.cluster.local:9090"
	DefaultMetricName       = "sla_pressure"
	DefaultLatencyTargetMS  = 250.0
	DefaultQueueTarget      = 100.0
	DefaultRPSTarget        = 500.0
	DefaultScaleTarget      = int64(100)
	DefaultActivationTarget = 0.0
	DefaultQueryTimeout     = 3 * time.Second
)

// Config contains process-wide defaults. Per-ScaledObject metadata can override
// the SLA targets and PromQL expressions without requiring a scaler restart.
type Config struct {
	GRPCAddr      string
	HTTPAddr      string
	PrometheusURL string
	QueryTimeout  time.Duration
}

// Load reads process configuration from environment variables.
func Load() (Config, error) {
	queryTimeout, err := durationFromEnv("QUERY_TIMEOUT", DefaultQueryTimeout)
	if err != nil {
		return Config{}, err
	}

	return Config{
		GRPCAddr:      stringFromEnv("GRPC_ADDR", DefaultGRPCAddr),
		HTTPAddr:      stringFromEnv("HTTP_ADDR", DefaultHTTPAddr),
		PrometheusURL: stringFromEnv("PROMETHEUS_URL", DefaultPrometheusURL),
		QueryTimeout:  queryTimeout,
	}, nil
}

func stringFromEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func durationFromEnv(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

func FloatFromMetadata(metadata map[string]string, key string, fallback float64) (float64, error) {
	value := metadata[key]
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("parse metadata %q as float: %w", key, err)
	}
	return parsed, nil
}

func Int64FromMetadata(metadata map[string]string, key string, fallback int64) (int64, error) {
	value := metadata[key]
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse metadata %q as int64: %w", key, err)
	}
	return parsed, nil
}

func StringFromMetadata(metadata map[string]string, key, fallback string) string {
	if value := metadata[key]; value != "" {
		return value
	}
	return fallback
}

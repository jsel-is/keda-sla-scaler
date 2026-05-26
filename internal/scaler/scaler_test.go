package scaler

import (
	"math"
	"testing"
)

func TestComputeSLAPressureAtTarget(t *testing.T) {
	got := computeSLAPressure(250, 250, 100, 100, 500, 500)
	if math.Abs(got-1.0) > 0.0001 {
		t.Fatalf("expected pressure 1.0 at all targets, got %f", got)
	}
}

func TestComputeSLAPressureWeightsSignals(t *testing.T) {
	got := computeSLAPressure(500, 250, 50, 100, 250, 500)
	want := 0.6*2.0 + 0.3*0.5 + 0.1*0.5
	if math.Abs(got-want) > 0.0001 {
		t.Fatalf("expected pressure %f, got %f", want, got)
	}
}

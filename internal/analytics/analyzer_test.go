package analytics

import (
	"encoding/json"
	"math"
	"sync"
	"testing"
	"time"
)

func TestRollingAverageAndPrediction(t *testing.T) {
	analyzer, err := NewAnalyzer(3, 2)
	if err != nil {
		t.Fatal(err)
	}
	values := []float64{1, 2, 3, 4}
	var snapshot Snapshot
	for i, value := range values {
		snapshot = analyzer.Add(Metric{
			Timestamp: time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC),
			CPU:       50,
			RPS:       value,
		})
	}
	if snapshot.AverageRPS != 3 {
		t.Fatalf("rolling average = %v, want 3", snapshot.AverageRPS)
	}
	if snapshot.PredictedRPS != 2 {
		t.Fatalf("prediction = %v, want previous average 2", snapshot.PredictedRPS)
	}
	if math.Abs(snapshot.StdDevRPS-math.Sqrt(2.0/3.0)) > 1e-9 {
		t.Fatalf("standard deviation = %v", snapshot.StdDevRPS)
	}
	if snapshot.Samples != 3 || snapshot.Count != 4 {
		t.Fatalf("unexpected counters: %+v", snapshot)
	}
}

func TestAnomalyUsesPreviousCompleteWindow(t *testing.T) {
	analyzer, err := NewAnalyzer(4, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []float64{10, 11, 9, 10} {
		analyzer.Add(Metric{Timestamp: time.Now(), CPU: 40, RPS: value})
	}
	snapshot := analyzer.Add(Metric{Timestamp: time.Now(), CPU: 40, RPS: 12})
	if !snapshot.IsAnomaly {
		t.Fatalf("expected anomaly, snapshot: %+v", snapshot)
	}
	if snapshot.ZScore <= 2 || snapshot.PredictedRPS != 10 {
		t.Fatalf("incorrect score or prediction: %+v", snapshot)
	}
}

func TestRegularValueIsNotAnomaly(t *testing.T) {
	analyzer, _ := NewAnalyzer(4, 2)
	for _, value := range []float64{10, 11, 9, 10, 10.5} {
		_ = analyzer.Add(Metric{Timestamp: time.Now(), CPU: 40, RPS: value})
	}
	if snapshot := analyzer.Snapshot(); snapshot.IsAnomaly {
		t.Fatalf("regular value marked as anomaly: %+v", snapshot)
	}
}

func TestConstantBaselineProducesFiniteJSON(t *testing.T) {
	analyzer, _ := NewAnalyzer(2, 2)
	analyzer.Add(Metric{Timestamp: time.Now(), CPU: 40, RPS: 10})
	analyzer.Add(Metric{Timestamp: time.Now(), CPU: 40, RPS: 10})
	snapshot := analyzer.Add(Metric{Timestamp: time.Now(), CPU: 40, RPS: 100})
	if !snapshot.IsAnomaly || math.IsInf(snapshot.ZScore, 0) || math.IsNaN(snapshot.ZScore) {
		t.Fatalf("unexpected zero-variance result: %+v", snapshot)
	}
	if _, err := json.Marshal(snapshot); err != nil {
		t.Fatalf("snapshot must be JSON serializable: %v", err)
	}
}

func TestAnalyzerConcurrentAccess(t *testing.T) {
	analyzer, _ := NewAnalyzer(50, 2)
	const goroutines = 10
	const perGoroutine = 100
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for j := 0; j < perGoroutine; j++ {
				analyzer.Add(Metric{Timestamp: time.Now(), CPU: 45, RPS: float64(offset + j)})
			}
		}(i)
	}
	wg.Wait()
	if got := analyzer.Snapshot().Count; got != goroutines*perGoroutine {
		t.Fatalf("count = %d, want %d", got, goroutines*perGoroutine)
	}
}

func TestMetricValidation(t *testing.T) {
	validTime := time.Now()
	tests := []struct {
		name    string
		metric  Metric
		wantErr bool
	}{
		{name: "valid", metric: Metric{Timestamp: validTime, CPU: 50, RPS: 1000}},
		{name: "missing timestamp", metric: Metric{CPU: 50, RPS: 1000}, wantErr: true},
		{name: "negative CPU", metric: Metric{Timestamp: validTime, CPU: -1, RPS: 1}, wantErr: true},
		{name: "CPU above 100", metric: Metric{Timestamp: validTime, CPU: 101, RPS: 1}, wantErr: true},
		{name: "negative RPS", metric: Metric{Timestamp: validTime, CPU: 50, RPS: -1}, wantErr: true},
		{name: "NaN RPS", metric: Metric{Timestamp: validTime, CPU: 50, RPS: math.NaN()}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.metric.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

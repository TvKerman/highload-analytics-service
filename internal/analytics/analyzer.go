package analytics

import (
	"errors"
	"math"
	"sync"
	"time"
)

const (
	DefaultWindowSize = 50
	DefaultThreshold  = 2.0
)

type Metric struct {
	Timestamp time.Time `json:"timestamp"`
	CPU       float64   `json:"cpu"`
	RPS       float64   `json:"rps"`
}

func (m Metric) Validate() error {
	if m.Timestamp.IsZero() {
		return errors.New("timestamp is required and must use RFC 3339")
	}
	if math.IsNaN(m.CPU) || math.IsInf(m.CPU, 0) || m.CPU < 0 || m.CPU > 100 {
		return errors.New("cpu must be a finite number between 0 and 100")
	}
	if math.IsNaN(m.RPS) || math.IsInf(m.RPS, 0) || m.RPS < 0 {
		return errors.New("rps must be a finite non-negative number")
	}
	return nil
}

type Snapshot struct {
	Count           uint64    `json:"count"`
	WindowSize      int       `json:"window_size"`
	Samples         int       `json:"samples"`
	AverageRPS      float64   `json:"average_rps"`
	StdDevRPS       float64   `json:"stddev_rps"`
	AverageCPU      float64   `json:"average_cpu"`
	PredictedRPS    float64   `json:"predicted_rps"`
	PredictionValid bool      `json:"prediction_valid"`
	ZScore          float64   `json:"z_score"`
	Threshold       float64   `json:"threshold"`
	IsAnomaly       bool      `json:"is_anomaly"`
	AnomalyCount    uint64    `json:"anomaly_count"`
	AnomalyRate     float64   `json:"anomaly_rate"`
	Latest          Metric    `json:"latest"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Analyzer struct {
	mu         sync.RWMutex
	windowSize int
	threshold  float64
	rps        []float64
	cpu        []float64
	next       int
	filled     int
	sumRPS     float64
	sumSquares float64
	sumCPU     float64
	count      uint64
	anomalies  uint64
	latest     Snapshot
}

func NewAnalyzer(windowSize int, threshold float64) (*Analyzer, error) {
	if windowSize < 2 {
		return nil, errors.New("window size must be at least 2")
	}
	if threshold <= 0 || math.IsNaN(threshold) || math.IsInf(threshold, 0) {
		return nil, errors.New("anomaly threshold must be a finite positive number")
	}
	return &Analyzer{
		windowSize: windowSize,
		threshold:  threshold,
		rps:        make([]float64, windowSize),
		cpu:        make([]float64, windowSize),
		latest:     Snapshot{WindowSize: windowSize, Threshold: threshold},
	}, nil
}

func (a *Analyzer) Add(metric Metric) Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()

	predicted := 0.0
	predictionValid := a.filled > 0
	if predictionValid {
		predicted = a.sumRPS / float64(a.filled)
	}

	zScore := 0.0
	isAnomaly := false
	if a.filled == a.windowSize {
		mean := a.sumRPS / float64(a.windowSize)
		stdDev := standardDeviation(a.sumRPS, a.sumSquares, a.filled)
		difference := math.Abs(metric.RPS - mean)
		if stdDev > 1e-9 {
			zScore = difference / stdDev
			isAnomaly = zScore > a.threshold
		} else if difference > 1e-9 {
			zScore = math.MaxFloat64
			isAnomaly = true
		}
	}

	if a.filled == a.windowSize {
		a.sumRPS -= a.rps[a.next]
		a.sumSquares -= a.rps[a.next] * a.rps[a.next]
		a.sumCPU -= a.cpu[a.next]
	} else {
		a.filled++
	}

	a.rps[a.next] = metric.RPS
	a.cpu[a.next] = metric.CPU
	a.sumRPS += metric.RPS
	a.sumSquares += metric.RPS * metric.RPS
	a.sumCPU += metric.CPU
	a.next = (a.next + 1) % a.windowSize
	a.count++
	if isAnomaly {
		a.anomalies++
	}

	a.latest = Snapshot{
		Count:           a.count,
		WindowSize:      a.windowSize,
		Samples:         a.filled,
		AverageRPS:      a.sumRPS / float64(a.filled),
		StdDevRPS:       standardDeviation(a.sumRPS, a.sumSquares, a.filled),
		AverageCPU:      a.sumCPU / float64(a.filled),
		PredictedRPS:    predicted,
		PredictionValid: predictionValid,
		ZScore:          zScore,
		Threshold:       a.threshold,
		IsAnomaly:       isAnomaly,
		AnomalyCount:    a.anomalies,
		AnomalyRate:     float64(a.anomalies) / float64(a.count),
		Latest:          metric,
		UpdatedAt:       time.Now().UTC(),
	}
	return a.latest
}

func (a *Analyzer) Snapshot() Snapshot {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.latest
}

func (a *Analyzer) Predict() (float64, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.filled == 0 {
		return 0, false
	}
	return a.sumRPS / float64(a.filled), true
}

func standardDeviation(sum, sumSquares float64, count int) float64 {
	if count < 2 {
		return 0
	}
	mean := sum / float64(count)
	variance := sumSquares/float64(count) - mean*mean
	if variance < 0 {
		variance = 0
	}
	return math.Sqrt(variance)
}

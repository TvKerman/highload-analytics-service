package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"time"

	"highload-service/internal/analytics"
)

type report struct {
	GeneratedAt           time.Time `json:"generated_at"`
	Seed                  int64     `json:"seed"`
	Events                int       `json:"events"`
	ScoredEvents          int       `json:"scored_events"`
	WindowSize            int       `json:"window_size"`
	Threshold             float64   `json:"threshold"`
	InjectedAnomalyRate   float64   `json:"injected_anomaly_rate"`
	TruePositive          int       `json:"true_positive"`
	TrueNegative          int       `json:"true_negative"`
	FalsePositive         int       `json:"false_positive"`
	FalseNegative         int       `json:"false_negative"`
	DetectionAccuracyPct  float64   `json:"detection_accuracy_pct"`
	DetectionPrecisionPct float64   `json:"detection_precision_pct"`
	DetectionRecallPct    float64   `json:"detection_recall_pct"`
	FalsePositiveRatePct  float64   `json:"false_positive_rate_pct"`
	ForecastAccuracyPct   float64   `json:"forecast_accuracy_pct"`
	Passed                bool      `json:"passed"`
}

func main() {
	events := flag.Int("events", 5000, "number of synthetic events")
	window := flag.Int("window", 50, "rolling window size")
	threshold := flag.Float64("threshold", 2, "z-score anomaly threshold")
	anomalyRate := flag.Float64("anomaly-rate", 0.02, "probability of an injected anomaly")
	seed := flag.Int64("seed", 42, "deterministic random seed")
	output := flag.String("output", "", "optional JSON report path")
	flag.Parse()

	if *events <= *window || *window < 2 || *anomalyRate < 0 || *anomalyRate > 1 {
		fmt.Fprintln(os.Stderr, "invalid parameters: events must exceed window; anomaly rate must be between 0 and 1")
		os.Exit(2)
	}
	analyzer, err := analytics.NewAnalyzer(*window, *threshold)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	result := evaluate(analyzer, *events, *window, *threshold, *anomalyRate, *seed)
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(encoded))
	if *output != "" {
		if err := os.WriteFile(*output, append(encoded, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if !result.Passed {
		os.Exit(1)
	}
}

func evaluate(analyzer *analytics.Analyzer, events, window int, threshold, anomalyRate float64, seed int64) report {
	rng := rand.New(rand.NewSource(seed))
	result := report{
		GeneratedAt:         time.Now().UTC(),
		Seed:                seed,
		Events:              events,
		WindowSize:          window,
		Threshold:           threshold,
		InjectedAnomalyRate: anomalyRate,
	}
	forecastTotal := 0.0
	forecastCount := 0
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for i := 0; i < events; i++ {
		injected := rng.Float64() < anomalyRate
		base := 1000 + 40*math.Sin(float64(i)/180)
		rps := base + rng.NormFloat64()*15
		if injected {
			rps *= 3.5 + rng.Float64()*2
		}
		cpu := math.Max(0, math.Min(100, 45+rps/50+rng.NormFloat64()*2))
		prediction, valid := analyzer.Predict()
		snapshot := analyzer.Add(analytics.Metric{
			Timestamp: start.Add(time.Duration(i) * time.Millisecond),
			CPU:       cpu,
			RPS:       rps,
		})
		if i < window {
			continue
		}
		result.ScoredEvents++
		switch {
		case injected && snapshot.IsAnomaly:
			result.TruePositive++
		case !injected && !snapshot.IsAnomaly:
			result.TrueNegative++
		case !injected && snapshot.IsAnomaly:
			result.FalsePositive++
		default:
			result.FalseNegative++
		}
		if valid && !injected && rps > 0 {
			accuracy := math.Max(0, 1-math.Abs(prediction-rps)/rps)
			forecastTotal += accuracy
			forecastCount++
		}
	}

	result.DetectionAccuracyPct = percentage(result.TruePositive+result.TrueNegative, result.ScoredEvents)
	result.DetectionPrecisionPct = percentage(result.TruePositive, result.TruePositive+result.FalsePositive)
	result.DetectionRecallPct = percentage(result.TruePositive, result.TruePositive+result.FalseNegative)
	result.FalsePositiveRatePct = percentage(result.FalsePositive, result.FalsePositive+result.TrueNegative)
	if forecastCount > 0 {
		result.ForecastAccuracyPct = 100 * forecastTotal / float64(forecastCount)
	}
	result.Passed = result.DetectionAccuracyPct > 70 &&
		result.ForecastAccuracyPct > 70 && result.FalsePositiveRatePct < 10
	return result
}

func percentage(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(part) / float64(total)
}

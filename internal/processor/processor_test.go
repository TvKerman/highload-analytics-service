package processor

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"highload-service/internal/analytics"
	"highload-service/internal/observability"

	"github.com/prometheus/client_golang/prometheus"
)

func TestProcessorDrainsQueueOnClose(t *testing.T) {
	analyzer, _ := analytics.NewAnalyzer(50, 2)
	metrics := observability.NewMetrics(prometheus.NewRegistry())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	processor := New(analyzer, nil, metrics, logger, 128, time.Second)
	processor.Start()
	for i := 0; i < 100; i++ {
		metric := analytics.Metric{Timestamp: time.Now(), CPU: 50, RPS: float64(100 + i)}
		if err := processor.Enqueue(context.Background(), metric); err != nil {
			t.Fatal(err)
		}
	}
	processor.Close()
	if got := processor.Snapshot().Count; got != 100 {
		t.Fatalf("processed count = %d, want 100", got)
	}
}

func TestProcessorBackpressure(t *testing.T) {
	analyzer, _ := analytics.NewAnalyzer(50, 2)
	metrics := observability.NewMetrics(prometheus.NewRegistry())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	processor := New(analyzer, nil, metrics, logger, 1, time.Second)
	metric := analytics.Metric{Timestamp: time.Now(), CPU: 50, RPS: 100}
	if err := processor.Enqueue(context.Background(), metric); err != nil {
		t.Fatal(err)
	}
	if err := processor.Enqueue(context.Background(), metric); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("error = %v, want ErrQueueFull", err)
	}
	processor.Start()
	processor.Close()
	if got := processor.Snapshot().Count; got != 1 {
		t.Fatalf("processed count = %d, want 1", got)
	}
}

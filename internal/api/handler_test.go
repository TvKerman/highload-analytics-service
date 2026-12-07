package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"highload-service/internal/analytics"
	"highload-service/internal/observability"

	"github.com/prometheus/client_golang/prometheus"
)

type fakeProcessor struct {
	mu       sync.Mutex
	events   []analytics.Metric
	snapshot analytics.Snapshot
}

func (f *fakeProcessor) Enqueue(_ context.Context, metric analytics.Metric) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, metric)
	f.snapshot.Count++
	f.snapshot.Latest = metric
	return nil
}

func (f *fakeProcessor) Snapshot() analytics.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshot
}

func (f *fakeProcessor) Latest() (analytics.Metric, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshot.Latest, f.snapshot.Count > 0
}

func newTestHandler() (http.Handler, *fakeProcessor) {
	registry := prometheus.NewRegistry()
	metrics := observability.NewMetrics(registry)
	processor := &fakeProcessor{}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	return NewHandler(processor, nil, registry, metrics, logger, false), processor
}

func TestIngestAndReadAnalysis(t *testing.T) {
	handler, processor := newTestHandler()
	payload := []byte(`{"timestamp":"2026-01-01T12:00:00Z","cpu":55.5,"rps":1000}`)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", bytes.NewReader(payload))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if len(processor.events) != 1 || processor.events[0].RPS != 1000 {
		t.Fatalf("unexpected events: %+v", processor.events)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/analysis", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("analysis status = %d", response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("latest status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestIngestRejectsInvalidPayload(t *testing.T) {
	handler, processor := newTestHandler()
	tests := []string{
		`{"cpu":50,"rps":100}`,
		`{"timestamp":"2026-01-01T12:00:00Z","cpu":101,"rps":100}`,
		`{"timestamp":"2026-01-01T12:00:00Z","cpu":50,"rps":-1}`,
		`{"timestamp":"2026-01-01T12:00:00Z","cpu":50,"rps":100,"unknown":true}`,
		`not-json`,
	}
	for _, payload := range tests {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", bytes.NewBufferString(payload))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("payload %q: status = %d", payload, response.Code)
		}
	}
	if len(processor.events) != 0 {
		t.Fatalf("invalid events reached processor: %+v", processor.events)
	}
}

func TestLatestWithoutData(t *testing.T) {
	handler, _ := newTestHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
}

func TestHealthAndMetricsEndpoints(t *testing.T) {
	handler, _ := newTestHandler()
	for _, path := range []string{"/healthz", "/readyz", "/analyze", "/metrics"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			t.Errorf("%s status = %d", path, response.Code)
		}
		if path == "/metrics" && !bytes.Contains(response.Body.Bytes(), []byte("highload_http_requests_total")) {
			t.Error("Prometheus response does not contain HTTP request metrics")
		}
	}
}

func TestMethodNotAllowed(t *testing.T) {
	handler, _ := newTestHandler()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	request.Header.Set("X-Test-Time", time.Now().String())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", response.Code)
	}
}

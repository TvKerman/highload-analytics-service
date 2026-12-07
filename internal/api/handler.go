package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	httppprof "net/http/pprof"
	"time"

	"highload-service/internal/analytics"
	"highload-service/internal/cache"
	"highload-service/internal/observability"
	"highload-service/internal/processor"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const maxRequestBody = 1 << 20

type AnalyticsProcessor interface {
	Enqueue(context.Context, analytics.Metric) error
	Snapshot() analytics.Snapshot
	Latest() (analytics.Metric, bool)
}

type Handler struct {
	processor AnalyticsProcessor
	cache     cache.Store
	metrics   *observability.Metrics
	logger    *slog.Logger
}

func NewHandler(
	analyticsProcessor AnalyticsProcessor,
	store cache.Store,
	registry *prometheus.Registry,
	metrics *observability.Metrics,
	logger *slog.Logger,
	pprofEnabled bool,
) http.Handler {
	h := &Handler{processor: analyticsProcessor, cache: store, metrics: metrics, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.index)
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /readyz", h.ready)
	mux.HandleFunc("POST /api/v1/metrics", h.ingest)
	mux.HandleFunc("GET /api/v1/metrics/latest", h.latestMetric)
	mux.HandleFunc("GET /api/v1/analysis", h.analysis)
	mux.HandleFunc("GET /analyze", h.analysis)
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	if pprofEnabled {
		mux.HandleFunc("/debug/pprof/", httppprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", httppprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", httppprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", httppprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", httppprof.Trace)
	}
	return h.instrument(mux)
}

func (h *Handler) index(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "highload-analytics",
		"version": "1.0.0",
		"endpoints": []string{
			"POST /api/v1/metrics", "GET /api/v1/metrics/latest",
			"GET /api/v1/analysis", "GET /analyze", "GET /metrics", "GET /healthz", "GET /readyz",
		},
	})
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	if h.cache != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		defer cancel()
		if err := h.cache.Ping(ctx); err != nil {
			h.metrics.IncCacheError("ping")
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "redis unavailable"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) ingest(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var metric analytics.Metric
	if err := decoder.Decode(&metric); err != nil {
		h.metrics.IncRejected()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	if err := metric.Validate(); err != nil {
		h.metrics.IncRejected()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := h.processor.Enqueue(r.Context(), metric); err != nil {
		status := http.StatusServiceUnavailable
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusRequestTimeout
		} else if !errors.Is(err, processor.ErrQueueFull) {
			status = http.StatusInternalServerError
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": true})
}

func (h *Handler) latestMetric(w http.ResponseWriter, r *http.Request) {
	if h.cache != nil {
		metric, err := h.cache.Metric(r.Context())
		if err == nil {
			writeJSON(w, http.StatusOK, metric)
			return
		}
		if !errors.Is(err, cache.ErrCacheMiss) {
			h.metrics.IncCacheError("get_metric")
			h.logger.Warn("cannot read cached metric", "error", err)
		}
	}
	metric, ok := h.processor.Latest()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no metrics received yet"})
		return
	}
	writeJSON(w, http.StatusOK, metric)
}

func (h *Handler) analysis(w http.ResponseWriter, r *http.Request) {
	if h.cache != nil {
		snapshot, err := h.cache.Snapshot(r.Context())
		if err == nil {
			writeJSON(w, http.StatusOK, snapshot)
			return
		}
		if !errors.Is(err, cache.ErrCacheMiss) {
			h.metrics.IncCacheError("get_snapshot")
			h.logger.Warn("cannot read cached analytics", "error", err)
		}
	}
	writeJSON(w, http.StatusOK, h.processor.Snapshot())
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(payload []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(payload)
}

func (h *Handler) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		wrapped := &responseWriter{ResponseWriter: w}
		next.ServeHTTP(wrapped, r)
		if wrapped.status == 0 {
			wrapped.status = http.StatusOK
		}
		route := "unmatched"
		switch r.URL.Path {
		case "/", "/healthz", "/readyz", "/api/v1/metrics",
			"/api/v1/metrics/latest", "/api/v1/analysis", "/analyze", "/metrics":
			route = r.URL.Path
		}
		h.metrics.ObserveHTTP(r.Method, route, wrapped.status, time.Since(started))
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

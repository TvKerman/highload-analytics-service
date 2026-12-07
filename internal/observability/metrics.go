package observability

import (
	"strconv"
	"time"

	"highload-service/internal/analytics"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

type Metrics struct {
	httpRequests *prometheus.CounterVec
	httpDuration *prometheus.HistogramVec
	accepted     prometheus.Counter
	rejected     prometheus.Counter
	processed    prometheus.Counter
	queueDropped prometheus.Counter
	queueDepth   prometheus.Gauge
	anomalies    prometheus.Counter
	anomalyRate  prometheus.Gauge
	smoothedRPS  prometheus.Gauge
	cacheErrors  *prometheus.CounterVec
}

func NewMetrics(registry *prometheus.Registry) *Metrics {
	m := &Metrics{
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "highload_http_requests_total",
			Help: "HTTP requests partitioned by method, route and status.",
		}, []string{"method", "route", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "highload_http_request_duration_seconds",
			Help:    "HTTP request latency.",
			Buckets: []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}, []string{"method", "route"}),
		accepted: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "highload_events_accepted_total",
			Help: "Valid events accepted into the processing queue.",
		}),
		rejected: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "highload_events_rejected_total",
			Help: "Events rejected by request validation.",
		}),
		processed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "highload_events_processed_total",
			Help: "Events processed by the analytics worker.",
		}),
		queueDropped: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "highload_queue_dropped_total",
			Help: "Events rejected because the processing queue was full.",
		}),
		queueDepth: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "highload_queue_depth",
			Help: "Current number of events waiting for analytics.",
		}),
		anomalies: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "highload_anomalies_total",
			Help: "Events classified as anomalies.",
		}),
		anomalyRate: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "highload_anomaly_rate",
			Help: "Ratio of anomalous events to all processed events.",
		}),
		smoothedRPS: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "highload_smoothed_rps",
			Help: "Rolling average of the observed RPS field.",
		}),
		cacheErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "highload_cache_errors_total",
			Help: "Redis operation failures partitioned by operation.",
		}, []string{"operation"}),
	}
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.httpRequests, m.httpDuration, m.accepted, m.rejected, m.processed,
		m.queueDropped, m.queueDepth, m.anomalies, m.anomalyRate, m.smoothedRPS,
		m.cacheErrors,
	)
	return m
}

func (m *Metrics) ObserveHTTP(method, route string, status int, duration time.Duration) {
	m.httpRequests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.httpDuration.WithLabelValues(method, route).Observe(duration.Seconds())
}

func (m *Metrics) IncRejected()            { m.rejected.Inc() }
func (m *Metrics) IncAccepted()            { m.accepted.Inc() }
func (m *Metrics) IncQueueDropped()        { m.queueDropped.Inc() }
func (m *Metrics) SetQueueDepth(n int)     { m.queueDepth.Set(float64(n)) }
func (m *Metrics) IncCacheError(op string) { m.cacheErrors.WithLabelValues(op).Inc() }

func (m *Metrics) ObserveProcessed(snapshot analytics.Snapshot) {
	m.processed.Inc()
	if snapshot.IsAnomaly {
		m.anomalies.Inc()
	}
	m.anomalyRate.Set(snapshot.AnomalyRate)
	m.smoothedRPS.Set(snapshot.AverageRPS)
}

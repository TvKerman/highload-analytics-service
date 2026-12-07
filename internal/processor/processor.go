package processor

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"highload-service/internal/analytics"
	"highload-service/internal/cache"
	"highload-service/internal/observability"
)

var ErrQueueFull = errors.New("analytics queue is full")

type Processor struct {
	analyzer    *analytics.Analyzer
	cache       cache.Store
	metrics     *observability.Metrics
	logger      *slog.Logger
	events      chan analytics.Metric
	writePeriod time.Duration
	workerWG    sync.WaitGroup
	cacheWG     sync.WaitGroup
	cancelCache context.CancelFunc
	closeOnce   sync.Once
}

func New(
	analyzer *analytics.Analyzer,
	store cache.Store,
	metrics *observability.Metrics,
	logger *slog.Logger,
	queueSize int,
	writePeriod time.Duration,
) *Processor {
	return &Processor{
		analyzer:    analyzer,
		cache:       store,
		metrics:     metrics,
		logger:      logger,
		events:      make(chan analytics.Metric, queueSize),
		writePeriod: writePeriod,
	}
}

func (p *Processor) Start() {
	p.workerWG.Add(1)
	go p.worker()
	if p.cache != nil {
		ctx, cancel := context.WithCancel(context.Background())
		p.cancelCache = cancel
		p.cacheWG.Add(1)
		go p.cacheWriter(ctx)
	}
}

func (p *Processor) Enqueue(ctx context.Context, metric analytics.Metric) error {
	select {
	case p.events <- metric:
		p.metrics.IncAccepted()
		p.metrics.SetQueueDepth(len(p.events))
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		p.metrics.IncQueueDropped()
		return ErrQueueFull
	}
}

func (p *Processor) Snapshot() analytics.Snapshot {
	return p.analyzer.Snapshot()
}

func (p *Processor) Latest() (analytics.Metric, bool) {
	snapshot := p.analyzer.Snapshot()
	return snapshot.Latest, snapshot.Count > 0
}

func (p *Processor) Close() {
	p.closeOnce.Do(func() {
		close(p.events)
		p.workerWG.Wait()
		if p.cancelCache != nil {
			p.flushCache()
			p.cancelCache()
			p.cacheWG.Wait()
		}
	})
}

func (p *Processor) worker() {
	defer p.workerWG.Done()
	for metric := range p.events {
		snapshot := p.analyzer.Add(metric)
		p.metrics.ObserveProcessed(snapshot)
		p.metrics.SetQueueDepth(len(p.events))
	}
}

func (p *Processor) cacheWriter(ctx context.Context) {
	defer p.cacheWG.Done()
	ticker := time.NewTicker(p.writePeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			p.flushCache()
		case <-ctx.Done():
			return
		}
	}
}

func (p *Processor) flushCache() {
	snapshot := p.Snapshot()
	if snapshot.Count == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := p.cache.SetSnapshot(ctx, snapshot); err != nil {
		p.metrics.IncCacheError("set_snapshot")
		p.logger.Warn("cannot cache analytics snapshot", "error", err)
	}
	if err := p.cache.SetMetric(ctx, snapshot.Latest); err != nil {
		p.metrics.IncCacheError("set_metric")
		p.logger.Warn("cannot cache latest metric", "error", err)
	}
}

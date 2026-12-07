package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"highload-service/internal/analytics"
	"highload-service/internal/api"
	"highload-service/internal/cache"
	"highload-service/internal/config"
	"highload-service/internal/observability"
	"highload-service/internal/processor"

	"github.com/prometheus/client_golang/prometheus"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	analyzer, err := analytics.NewAnalyzer(cfg.WindowSize, cfg.AnomalyThreshold)
	if err != nil {
		return err
	}
	registry := prometheus.NewRegistry()
	metrics := observability.NewMetrics(registry)

	var store cache.Store
	if cfg.RedisEnabled {
		redisStore := cache.NewRedisStore(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cfg.CacheTTL)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err = redisStore.Ping(ctx)
		cancel()
		if err != nil {
			_ = redisStore.Close()
			return errors.New("Redis is enabled but unavailable: " + err.Error())
		}
		store = redisStore
		defer func() {
			if err := redisStore.Close(); err != nil {
				logger.Warn("cannot close Redis client", "error", err)
			}
		}()
		logger.Info("Redis connection established", "address", cfg.RedisAddr)
	} else {
		logger.Warn("Redis cache is disabled")
	}

	worker := processor.New(analyzer, store, metrics, logger, cfg.QueueSize, cfg.CacheWriteInterval)
	worker.Start()
	defer worker.Close()

	handler := api.NewHandler(worker, store, registry, metrics, logger, cfg.PprofEnabled)
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("HTTP server started", "address", cfg.HTTPAddr)
		serverErrors <- server.ListenAndServe()
	}()

	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-signalContext.Done():
		logger.Info("shutdown signal received")
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		return err
	}
	logger.Info("HTTP server stopped gracefully")
	return nil
}

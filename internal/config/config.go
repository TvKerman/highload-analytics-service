package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr           string
	RedisEnabled       bool
	RedisAddr          string
	RedisPassword      string
	RedisDB            int
	CacheTTL           time.Duration
	CacheWriteInterval time.Duration
	QueueSize          int
	WindowSize         int
	AnomalyThreshold   float64
	ShutdownTimeout    time.Duration
	PprofEnabled       bool
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:           ":8080",
		RedisEnabled:       true,
		RedisAddr:          "localhost:6379",
		RedisDB:            0,
		CacheTTL:           time.Second,
		CacheWriteInterval: 250 * time.Millisecond,
		QueueSize:          4096,
		WindowSize:         50,
		AnomalyThreshold:   2,
		ShutdownTimeout:    10 * time.Second,
		PprofEnabled:       true,
	}

	var err error
	if cfg.HTTPAddr, err = stringEnv("HTTP_ADDR", cfg.HTTPAddr); err != nil {
		return cfg, err
	}
	if cfg.RedisEnabled, err = boolEnv("REDIS_ENABLED", cfg.RedisEnabled); err != nil {
		return cfg, err
	}
	if cfg.RedisAddr, err = stringEnv("REDIS_ADDR", cfg.RedisAddr); err != nil {
		return cfg, err
	}
	cfg.RedisPassword = os.Getenv("REDIS_PASSWORD")
	if cfg.RedisDB, err = intEnv("REDIS_DB", cfg.RedisDB); err != nil {
		return cfg, err
	}
	if cfg.CacheTTL, err = durationEnv("CACHE_TTL", cfg.CacheTTL); err != nil {
		return cfg, err
	}
	if cfg.CacheWriteInterval, err = durationEnv("CACHE_WRITE_INTERVAL", cfg.CacheWriteInterval); err != nil {
		return cfg, err
	}
	if cfg.QueueSize, err = intEnv("EVENT_QUEUE_SIZE", cfg.QueueSize); err != nil {
		return cfg, err
	}
	if cfg.WindowSize, err = intEnv("ANALYTICS_WINDOW", cfg.WindowSize); err != nil {
		return cfg, err
	}
	if cfg.AnomalyThreshold, err = floatEnv("ANOMALY_THRESHOLD", cfg.AnomalyThreshold); err != nil {
		return cfg, err
	}
	if cfg.ShutdownTimeout, err = durationEnv("SHUTDOWN_TIMEOUT", cfg.ShutdownTimeout); err != nil {
		return cfg, err
	}
	if cfg.PprofEnabled, err = boolEnv("PPROF_ENABLED", cfg.PprofEnabled); err != nil {
		return cfg, err
	}

	if cfg.HTTPAddr == "" || cfg.RedisAddr == "" {
		return cfg, fmt.Errorf("HTTP_ADDR and REDIS_ADDR cannot be empty")
	}
	if cfg.QueueSize < 1 || cfg.WindowSize < 2 || cfg.RedisDB < 0 {
		return cfg, fmt.Errorf("queue size and Redis DB must be non-negative; analytics window must be at least 2")
	}
	if cfg.CacheTTL <= 0 || cfg.CacheWriteInterval <= 0 || cfg.ShutdownTimeout <= 0 {
		return cfg, fmt.Errorf("cache and shutdown durations must be positive")
	}
	return cfg, nil
}

func stringEnv(key, fallback string) (string, error) {
	if value, ok := os.LookupEnv(key); ok {
		return value, nil
	}
	return fallback, nil
}

func boolEnv(key string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s: %w", key, err)
	}
	return parsed, nil
}

func intEnv(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return parsed, nil
}

func floatEnv(key string, fallback float64) (float64, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return parsed, nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return parsed, nil
}

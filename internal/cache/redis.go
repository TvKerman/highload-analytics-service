package cache

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"highload-service/internal/analytics"

	"github.com/redis/go-redis/v9"
)

const (
	analysisKey = "highload:analysis:latest"
	metricKey   = "highload:metric:latest"
)

var ErrCacheMiss = errors.New("cache miss")

type Store interface {
	Ping(context.Context) error
	SetSnapshot(context.Context, analytics.Snapshot) error
	Snapshot(context.Context) (analytics.Snapshot, error)
	SetMetric(context.Context, analytics.Metric) error
	Metric(context.Context) (analytics.Metric, error)
	Close() error
}

type RedisStore struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisStore(addr, password string, db int, ttl time.Duration) *RedisStore {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
		PoolSize:     32,
		MinIdleConns: 2,
	})
	return &RedisStore{client: client, ttl: ttl}
}

func (s *RedisStore) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

func (s *RedisStore) SetSnapshot(ctx context.Context, snapshot analytics.Snapshot) error {
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, analysisKey, payload, s.ttl).Err()
}

func (s *RedisStore) Snapshot(ctx context.Context) (analytics.Snapshot, error) {
	payload, err := s.client.Get(ctx, analysisKey).Bytes()
	if errors.Is(err, redis.Nil) {
		return analytics.Snapshot{}, ErrCacheMiss
	}
	if err != nil {
		return analytics.Snapshot{}, err
	}
	var snapshot analytics.Snapshot
	if err := json.Unmarshal(payload, &snapshot); err != nil {
		return analytics.Snapshot{}, err
	}
	return snapshot, nil
}

func (s *RedisStore) SetMetric(ctx context.Context, metric analytics.Metric) error {
	payload, err := json.Marshal(metric)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, metricKey, payload, s.ttl).Err()
}

func (s *RedisStore) Metric(ctx context.Context) (analytics.Metric, error) {
	payload, err := s.client.Get(ctx, metricKey).Bytes()
	if errors.Is(err, redis.Nil) {
		return analytics.Metric{}, ErrCacheMiss
	}
	if err != nil {
		return analytics.Metric{}, err
	}
	var metric analytics.Metric
	if err := json.Unmarshal(payload, &metric); err != nil {
		return analytics.Metric{}, err
	}
	return metric, nil
}

func (s *RedisStore) Close() error {
	return s.client.Close()
}

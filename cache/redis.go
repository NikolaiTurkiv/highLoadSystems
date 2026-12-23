package cache

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"stream-service/metrics"
)

var ErrMiss = errors.New("cached result not found")

const latestKey = "stream:analysis:latest"

type Redis struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedis(address string, ttl time.Duration) *Redis {
	return &Redis{
		client: redis.NewClient(&redis.Options{
			Addr: address, MaxRetries: -1,
			DialTimeout:           200 * time.Millisecond,
			ReadTimeout:           200 * time.Millisecond,
			WriteTimeout:          200 * time.Millisecond,
			ContextTimeoutEnabled: true,
		}),
		ttl: ttl,
	}
}

func (r *Redis) SetLatest(ctx context.Context, data []byte) error {
	start := time.Now()
	err := r.client.Set(ctx, latestKey, data, r.ttl).Err()
	outcome := "ok"
	if err != nil {
		outcome = "error"
	}
	metrics.RecordCache("set", outcome, time.Since(start))
	return err
}

func (r *Redis) Latest(ctx context.Context) ([]byte, error) {
	start := time.Now()
	data, err := r.client.Get(ctx, latestKey).Bytes()
	outcome := "hit"
	if errors.Is(err, redis.Nil) {
		outcome = "miss"
	} else if err != nil {
		outcome = "error"
	}
	metrics.RecordCache("get", outcome, time.Since(start))
	if errors.Is(err, redis.Nil) {
		return nil, ErrMiss
	}
	return data, err
}

func (r *Redis) Close() error {
	return r.client.Close()
}

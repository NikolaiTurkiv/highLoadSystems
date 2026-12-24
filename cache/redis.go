package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"stream-service/analytics"
	"stream-service/metrics"
)

var ErrMiss = errors.New("cached result not found")

const latestKey = "stream:analysis:latest"

type Redis struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedis(address, password string, ttl time.Duration) *Redis {
	return &Redis{
		client: redis.NewClient(&redis.Options{
			Addr: address, Password: password, MaxRetries: -1,
			DialTimeout:           200 * time.Millisecond,
			ReadTimeout:           200 * time.Millisecond,
			WriteTimeout:          200 * time.Millisecond,
			ContextTimeoutEnabled: true,
		}),
		ttl: ttl,
	}
}

const windowKey = "stream:analysis:window"

// The script returns the previous window and updates it in one Redis operation.
var appendWindow = redis.NewScript(`
local previous = redis.call("LRANGE", KEYS[1], 0, -1)
redis.call("RPUSH", KEYS[1], ARGV[1])
redis.call("LTRIM", KEYS[1], -tonumber(ARGV[2]), -1)
return previous
`)

func (r *Redis) AppendEvent(ctx context.Context, event analytics.Event) ([]analytics.Event, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	values, err := appendWindow.Run(ctx, r.client, []string{windowKey}, data, analytics.WindowSize).Slice()
	outcome := "ok"
	if err != nil {
		outcome = "error"
	}
	metrics.RecordCache("append", outcome, time.Since(start))
	if err != nil {
		return nil, err
	}
	previous := make([]analytics.Event, 0, len(values))
	for _, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("unexpected Redis window entry type %T", value)
		}
		var item analytics.Event
		if err := json.Unmarshal([]byte(text), &item); err != nil {
			return nil, fmt.Errorf("decode Redis window: %w", err)
		}
		previous = append(previous, item)
	}
	return previous, nil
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

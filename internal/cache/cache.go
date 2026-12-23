package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/auth"
	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

type Tasks struct {
	redis   *redis.Client
	ttl     time.Duration
	flights singleflight.Group
	hits    *prometheus.CounterVec
	log     *slog.Logger
}

func Open(raw string) (*redis.Client, error) {
	opts, err := redis.ParseURL(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid REDIS_URL")
	}
	opts.ContextTimeoutEnabled = true
	return redis.NewClient(opts), nil
}
func NewTasks(client *redis.Client, ttl time.Duration, registry prometheus.Registerer, log *slog.Logger) *Tasks {
	hits := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "task_cache_lookups_total", Help: "Task cache lookups by result."}, []string{"result"})
	registry.MustRegister(hits)
	return &Tasks{redis: client, ttl: ttl, hits: hits, log: log}
}
func key(owner, id int64) string { return fmt.Sprintf("boilerplate:task:{%d:%d}", owner, id) }

var putIfCurrent = redis.NewScript(`
local generation = redis.call('GET', KEYS[2]) or ''
if generation == ARGV[1] then
 return redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
end
return 0`)
var invalidate = redis.NewScript(`
redis.call('SET', KEYS[2], ARGV[1], 'PX', ARGV[2])
return redis.call('DEL', KEYS[1])`)

func (c *Tasks) Get(ctx context.Context, owner, id int64, load func(context.Context) (models.Task, error)) (models.Task, error) {
	name := key(owner, id)
	var task models.Task
	cacheCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	values, err := c.redis.MGet(cacheCtx, name, name+":generation").Result()
	cancel()
	if err != nil {
		c.hits.WithLabelValues("unavailable").Inc()
		return load(ctx)
	}
	if raw, ok := values[0].(string); ok && json.Unmarshal([]byte(raw), &task) == nil {
		c.hits.WithLabelValues("hit").Inc()
		return task, nil
	}
	c.hits.WithLabelValues("miss").Inc()
	generation, _ := values[1].(string)
	result := c.flights.DoChan(name+":"+generation, func() (any, error) {
		// A canceled caller must not cancel the shared lookup for other readers.
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		task, err := load(work)
		if err != nil {
			return nil, err
		}
		body, err := json.Marshal(task)
		if err == nil {
			cacheWork, stop := context.WithTimeout(work, 200*time.Millisecond)
			defer stop()
			_ = putIfCurrent.Run(cacheWork, c.redis, []string{name, name + ":generation"}, generation, body, c.ttl.Milliseconds()).Err()
		}
		return task, nil
	})
	select {
	case <-ctx.Done():
		return models.Task{}, ctx.Err()
	case value := <-result:
		if value.Err != nil {
			return models.Task{}, value.Err
		}
		return value.Val.(models.Task), nil
	}
}
func (c *Tasks) Invalidate(ctx context.Context, owner, id int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 300*time.Millisecond)
	defer cancel()
	name := key(owner, id)
	generation, err := auth.RandomToken()
	if err == nil {
		err = invalidate.Run(ctx, c.redis, []string{name, name + ":generation"}, generation, (c.ttl + 5*time.Second).Milliseconds()).Err()
	}
	if err != nil {
		c.log.WarnContext(ctx, "task cache invalidation failed", "error_type", fmt.Sprintf("%T", err))
	}
}

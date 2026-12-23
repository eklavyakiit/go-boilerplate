package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/auth"
	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
)

const stream = "boilerplate:reminders"
const group = "reminder-workers"

type Store interface {
	PublishDue(context.Context, func(context.Context, int64, int) error) (bool, error)
	ExecuteJob(context.Context, int64, int, func(context.Context, models.Job) error) (models.Job, string, error)
}
type Worker struct {
	store    Store
	redis    *redis.Client
	log      *slog.Logger
	deliver  func(context.Context, models.Job) error
	results  *prometheus.CounterVec
	failures prometheus.Counter
	duration prometheus.Histogram
}

func New(store Store, client *redis.Client, log *slog.Logger, registry prometheus.Registerer, deliver func(context.Context, models.Job) error) *Worker {
	results := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "jobs_processed_total", Help: "Reminder deliveries by outcome."}, []string{"outcome"})
	failures := prometheus.NewCounter(prometheus.CounterOpts{Name: "job_failures_total", Help: "Failed reminder attempts or processing errors."})
	duration := prometheus.NewHistogram(prometheus.HistogramOpts{Name: "job_processing_duration_seconds", Help: "Reminder processing duration."})
	registry.MustRegister(results, failures, duration)
	return &Worker{store, client, log, deliver, results, failures, duration}
}
func (w *Worker) ensureGroup(ctx context.Context) error {
	err := w.redis.XGroupCreateMkStream(ctx, stream, group, "0").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP ") {
		return err
	}
	return nil
}
func (w *Worker) Run(ctx context.Context, concurrency int) error {
	if concurrency < 1 {
		return errors.New("worker concurrency must be positive")
	}
	if err := w.ensureGroup(ctx); err != nil {
		return fmt.Errorf("create Redis consumer group: %w", err)
	}
	name, err := auth.RandomToken()
	if err != nil {
		return err
	}
	deliveries := make(chan redis.XMessage, concurrency)
	var workers sync.WaitGroup
	workers.Add(concurrency + 2)
	go func() { defer workers.Done(); w.publish(ctx) }()
	go func() { defer workers.Done(); defer close(deliveries); w.consume(ctx, name, deliveries) }()
	for range concurrency {
		go func() {
			defer workers.Done()
			for message := range deliveries {
				if ctx.Err() != nil {
					return
				}
				w.process(ctx, message)
			}
		}()
	}
	workers.Wait()
	return nil
}
func (w *Worker) publish(ctx context.Context) {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		found, err := w.store.PublishDue(attempt, func(ctx context.Context, id int64, try int) error {
			return w.redis.XAdd(ctx, &redis.XAddArgs{Stream: stream, Values: map[string]any{"job_id": id, "attempt": try}}).Err()
		})
		cancel()
		if err != nil && ctx.Err() == nil {
			w.log.Warn("outbox publication failed", "error_type", fmt.Sprintf("%T", err))
		}
		if err != nil || !found {
			wait(ctx, 500*time.Millisecond)
		}
	}
}
func (w *Worker) consume(ctx context.Context, name string, dst chan<- redis.XMessage) {
	cursor := "0-0"
	for ctx.Err() == nil {
		messages, next, err := w.redis.XAutoClaim(ctx, &redis.XAutoClaimArgs{
			Stream: stream, Group: group, Consumer: name, MinIdle: 30 * time.Second, Start: cursor, Count: 16,
		}).Result()
		if err == nil {
			cursor = next
			if !dispatch(ctx, dst, messages) {
				return
			}
			streams, readErr := w.redis.XReadGroup(ctx, &redis.XReadGroupArgs{
				Group: group, Consumer: name, Streams: []string{stream, ">"}, Count: 16, Block: time.Second,
			}).Result()
			err = readErr
			for _, batch := range streams {
				if !dispatch(ctx, dst, batch.Messages) {
					return
				}
			}
		}
		if err != nil && !errors.Is(err, redis.Nil) && ctx.Err() == nil {
			w.log.Warn("queue read failed", "error_type", fmt.Sprintf("%T", err))
			_ = w.ensureGroup(ctx)
			wait(ctx, time.Second)
		}
	}
}
func dispatch(ctx context.Context, dst chan<- redis.XMessage, messages []redis.XMessage) bool {
	for _, message := range messages {
		select {
		case dst <- message:
		case <-ctx.Done():
			return false
		}
	}
	return true
}
func (w *Worker) process(ctx context.Context, message redis.XMessage) {
	started := time.Now()
	defer func() { w.duration.Observe(time.Since(started).Seconds()) }()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	id, idErr := strconv.ParseInt(fmt.Sprint(message.Values["job_id"]), 10, 64)
	attempt, attemptErr := strconv.Atoi(fmt.Sprint(message.Values["attempt"]))
	if idErr != nil || attemptErr != nil || id < 1 || attempt < 0 {
		w.log.Error("discarding invalid queue message", "stream_id", message.ID)
		w.results.WithLabelValues("invalid").Inc()
		w.failures.Inc()
	} else {
		job, outcome, err := w.store.ExecuteJob(ctx, id, attempt, w.deliver)
		if err != nil {
			w.failures.Inc()
			w.log.Warn("job transaction failed", "job_id", id, "error_type", fmt.Sprintf("%T", err))
			return
		}
		w.results.WithLabelValues(outcome).Inc()
		if outcome == "retry" || outcome == "dead" {
			w.failures.Inc()
		}
		if outcome == "succeeded" {
			w.log.Info("task reminder delivered", "job_id", id, "task_id", job.TaskID, "attempt", job.Attempts)
		} else if outcome != "duplicate" {
			w.log.Info("reminder processed", "job_id", id, "task_id", job.TaskID, "attempt", job.Attempts, "outcome", outcome)
		}
	}
	// Only acknowledge after SQL has committed. A failed acknowledgement is safe to retry.
	if _, err := w.redis.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.XAck(ctx, stream, group, message.ID)
		pipe.XDel(ctx, stream, message.ID)
		return nil
	}); err != nil {
		w.log.Warn("queue acknowledgement failed", "stream_id", message.ID)
	}
}
func wait(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

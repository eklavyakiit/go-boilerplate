package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/cache"
	"github.com/eklavyakiit/go-boilerplate/internal/config"
	"github.com/eklavyakiit/go-boilerplate/internal/database"
	"github.com/eklavyakiit/go-boilerplate/internal/jobs"
	"github.com/eklavyakiit/go-boilerplate/internal/repository"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	cfg, err := config.Load(false)
	if err != nil {
		return err
	}
	log := utils.Logger(cfg.Environment, cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := database.Open(startup, cfg.DatabaseURL, int32(cfg.PoolMin), int32(cfg.PoolMax))
	if err != nil {
		return fmt.Errorf("PostgreSQL initialization failed (%T)", err)
	}
	defer pool.Close()
	client, err := cache.Open(cfg.RedisURL)
	if err != nil {
		return err
	}
	defer client.Close()
	if err = client.Ping(startup).Err(); err != nil {
		return fmt.Errorf("Redis initialization failed (%T)", err)
	}
	cancel()
	registry := prometheus.NewRegistry()
	if addr := os.Getenv("WORKER_METRICS_ADDR"); addr != "" {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
		server := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
		defer server.Close()
		go func() {
			if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("worker metrics server failed", "error", err)
			}
		}()
	}
	// The durable notification effect is the successful state transition in SQL.
	// The worker emits an operator-visible reminder log after that transition commits.
	worker := jobs.New(repository.New(pool), client, log, registry, nil)
	log.Info("worker started", "concurrency", cfg.WorkerConcurrency)
	if err = worker.Run(ctx, cfg.WorkerConcurrency); err != nil {
		return fmt.Errorf("queue initialization failed (%T)", err)
	}
	log.Info("worker stopped")
	return nil
}

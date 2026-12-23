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
	"strconv"
	"syscall"
	"time"

	"github.com/eklavyakiit/go-boilerplate/docs"
	"github.com/eklavyakiit/go-boilerplate/internal/auth"
	"github.com/eklavyakiit/go-boilerplate/internal/cache"
	"github.com/eklavyakiit/go-boilerplate/internal/config"
	"github.com/eklavyakiit/go-boilerplate/internal/database"
	"github.com/eklavyakiit/go-boilerplate/internal/handlers"
	"github.com/eklavyakiit/go-boilerplate/internal/repository"
	"github.com/eklavyakiit/go-boilerplate/internal/routes"
	"github.com/eklavyakiit/go-boilerplate/internal/services"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/prometheus/client_golang/prometheus"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("API command failed", "error", err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "migrate" || (args[1] != "up" && args[1] != "down-one") {
			return errors.New("usage: api [migrate up|down-one]")
		}
		raw := os.Getenv("DATABASE_URL")
		if raw == "" {
			return errors.New("DATABASE_URL is required")
		}
		steps := 0
		if args[1] == "down-one" {
			steps = -1
		}
		if err := database.Migrate(raw, steps); err != nil {
			return fmt.Errorf("migration failed (%T); inspect database connectivity and migration state", err)
		}
		return nil
	}
	cfg, err := config.Load(true)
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
	registry.MustRegister(prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	store := repository.New(pool)
	tokens := auth.NewTokens(cfg.JWTSecret, cfg.AccessTTL)
	identity, err := services.NewAuth(store, tokens, cfg.RefreshTTL)
	if err != nil {
		return err
	}
	tasks := services.NewTasks(store, cache.NewTasks(client, cfg.CacheTTL, registry, log))
	handler := routes.New(routes.Dependencies{Config: cfg, Log: log, Redis: client, Registry: registry, Tokens: tokens,
		Auth: handlers.Auth{Service: identity, Log: log}, Tasks: handlers.Tasks{Service: tasks, Log: log},
		Checks: []func(context.Context) error{pool.Ping, func(ctx context.Context) error { return client.Ping(ctx).Err() }}, Docs: docs.Handler()})
	server := &http.Server{
		Addr: net.JoinHostPort(cfg.Bind, strconv.Itoa(cfg.Port)), Handler: handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout, ReadTimeout: cfg.ReadTimeout, WriteTimeout: cfg.WriteTimeout,
		IdleTimeout: cfg.IdleTimeout, MaxHeaderBytes: 32 << 10, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelError),
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	log.Info("API listening", "address", listener.Addr())
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		stop()
		log.Info("API shutting down")
		drain, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}

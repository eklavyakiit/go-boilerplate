package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"log/slog"
)

type Config struct {
	Environment, Bind, DatabaseURL, RedisURL, JWTSecret, MetricsToken            string
	Port, PoolMin, PoolMax, RateLimit, AuthRateLimit, WorkerConcurrency          int
	MaxBody                                                                      int64
	AccessTTL, RefreshTTL, CacheTTL, RateWindow, RequestTimeout, ShutdownTimeout time.Duration
	ReadHeaderTimeout, ReadTimeout, WriteTimeout, IdleTimeout                    time.Duration
	Origins                                                                      []string
	TrustedProxies                                                               []netip.Prefix
	LogLevel                                                                     slog.Level
	Docs                                                                         bool
}

func Load(api bool) (Config, error) {
	cfg := Config{
		Environment: env("APP_ENV", "development"), Bind: os.Getenv("HTTP_BIND"),
		DatabaseURL: os.Getenv("DATABASE_URL"), RedisURL: os.Getenv("REDIS_URL"),
		JWTSecret: os.Getenv("JWT_SECRET"), MetricsToken: os.Getenv("METRICS_TOKEN"),
	}
	if cfg.Environment != "development" && cfg.Environment != "test" && cfg.Environment != "production" {
		return cfg, errors.New("invalid APP_ENV")
	}
	if cfg.DatabaseURL == "" || cfg.RedisURL == "" {
		return cfg, errors.New("DATABASE_URL and REDIS_URL are required")
	}
	if api && len(cfg.JWTSecret) < 32 {
		return cfg, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	if cfg.Environment == "production" && cfg.MetricsToken != "" && len(cfg.MetricsToken) < 32 {
		return cfg, errors.New("METRICS_TOKEN must contain at least 32 bytes")
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(env("LOG_LEVEL", "info"))); err != nil {
		return cfg, errors.New("invalid LOG_LEVEL")
	}
	portName := "HTTP_PORT"
	if os.Getenv("PORT") != "" {
		portName = "PORT"
	}
	for _, setting := range []struct {
		name               string
		target             *int
		fallback, min, max int
	}{
		{portName, &cfg.Port, 8080, 1, 65535}, {"DB_POOL_MIN", &cfg.PoolMin, 1, 0, 1000}, {"DB_POOL_MAX", &cfg.PoolMax, 10, 1, 1000},
		{"RATE_LIMIT", &cfg.RateLimit, 120, 1, 100000}, {"AUTH_RATE_LIMIT", &cfg.AuthRateLimit, 15, 1, 100000},
		{"WORKER_CONCURRENCY", &cfg.WorkerConcurrency, 4, 1, 128},
	} {
		value, err := strconv.Atoi(env(setting.name, strconv.Itoa(setting.fallback)))
		if err != nil || value < setting.min || value > setting.max {
			return cfg, fmt.Errorf("invalid %s", setting.name)
		}
		*setting.target = value
	}
	var err error
	cfg.MaxBody, err = strconv.ParseInt(env("MAX_BODY_BYTES", "1048576"), 10, 64)
	if err != nil || cfg.MaxBody < 1 || cfg.MaxBody > 32*1024*1024 {
		return cfg, errors.New("invalid MAX_BODY_BYTES")
	}
	for _, setting := range []struct {
		name     string
		target   *time.Duration
		fallback time.Duration
	}{
		{"ACCESS_TTL", &cfg.AccessTTL, 15 * time.Minute}, {"REFRESH_TTL", &cfg.RefreshTTL, 7 * 24 * time.Hour},
		{"CACHE_TTL", &cfg.CacheTTL, 30 * time.Second}, {"RATE_WINDOW", &cfg.RateWindow, time.Minute},
		{"REQUEST_TIMEOUT", &cfg.RequestTimeout, 8 * time.Second}, {"SHUTDOWN_TIMEOUT", &cfg.ShutdownTimeout, 10 * time.Second},
		{"READ_HEADER_TIMEOUT", &cfg.ReadHeaderTimeout, 5 * time.Second}, {"READ_TIMEOUT", &cfg.ReadTimeout, 10 * time.Second},
		{"WRITE_TIMEOUT", &cfg.WriteTimeout, 15 * time.Second}, {"IDLE_TIMEOUT", &cfg.IdleTimeout, time.Minute},
	} {
		value, err := time.ParseDuration(env(setting.name, setting.fallback.String()))
		if err != nil || value < time.Second || value > 365*24*time.Hour {
			return cfg, fmt.Errorf("invalid %s", setting.name)
		}
		*setting.target = value
	}
	if cfg.PoolMin > cfg.PoolMax || cfg.RefreshTTL <= cfg.AccessTTL || cfg.RequestTimeout >= cfg.WriteTimeout || cfg.AuthRateLimit > cfg.RateLimit {
		return cfg, errors.New("inconsistent pool limits, token lifetimes, HTTP timeouts or rate limits")
	}
	for _, origin := range split(os.Getenv("CORS_ORIGINS")) {
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil || origin != parsed.Scheme+"://"+parsed.Host {
			return cfg, errors.New("invalid CORS_ORIGINS entry")
		}
		cfg.Origins = append(cfg.Origins, origin)
	}
	for _, item := range split(os.Getenv("TRUSTED_PROXY_CIDRS")) {
		prefix, err := netip.ParsePrefix(item)
		if err != nil || prefix.Bits() == 0 {
			return cfg, errors.New("invalid TRUSTED_PROXY_CIDRS entry")
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, prefix.Masked())
	}
	cfg.Docs, err = strconv.ParseBool(env("ENABLE_DOCS", "false"))
	if err != nil {
		return cfg, errors.New("invalid ENABLE_DOCS")
	}
	cfg.Docs = cfg.Docs && cfg.Environment != "production"
	return cfg, nil
}
func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
func split(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

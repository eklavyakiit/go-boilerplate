package routes

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/eklavyakiit/go-boilerplate/internal/auth"
	"github.com/eklavyakiit/go-boilerplate/internal/config"
	"github.com/eklavyakiit/go-boilerplate/internal/handlers"
	"github.com/eklavyakiit/go-boilerplate/internal/middleware"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

type Dependencies struct {
	Config   config.Config
	Log      *slog.Logger
	Redis    *redis.Client
	Registry *prometheus.Registry
	Tokens   *auth.Tokens
	Auth     handlers.Auth
	Tasks    handlers.Tasks
	Checks   []func(context.Context) error
	Docs     http.Handler
}

func New(d Dependencies) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_ = utils.WriteJSON(w, 200, map[string]string{"name": "go-boilerplate", "version": "v1"})
	})
	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /healthz", handlers.Health)
	mux.HandleFunc("GET /ready", handlers.Ready(d.Log, d.Checks...))
	metrics := promhttp.HandlerFor(d.Registry, promhttp.HandlerOpts{})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if d.Config.MetricsToken != "" {
			if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(d.Config.MetricsToken)) != 1 {
				utils.WriteError(w, r, d.Log, utils.ErrUnauthorized)
				return
			}
		} else if d.Config.Environment == "production" {
			utils.WriteError(w, r, d.Log, utils.ErrNotFound)
			return
		}
		metrics.ServeHTTP(w, r)
	})
	if d.Config.Docs && d.Docs != nil {
		mux.Handle("GET /docs/", d.Docs)
	}

	general := middleware.RateLimit(d.Redis, "api", d.Config.RateLimit, d.Config.RateWindow, d.Config.TrustedProxies, d.Log)
	restrictive := middleware.RateLimit(d.Redis, "auth", d.Config.AuthRateLimit, d.Config.RateWindow, d.Config.TrustedProxies, d.Log)
	authenticated := middleware.Authenticate(d.Tokens, d.Log)
	for pattern, handler := range map[string]http.HandlerFunc{
		"POST /api/v1/auth/register": d.Auth.Register, "POST /api/v1/auth/login": d.Auth.Login,
		"POST /api/v1/auth/refresh": d.Auth.Refresh, "POST /api/v1/auth/logout": d.Auth.Logout,
	} {
		mux.Handle(pattern, middleware.Chain(handler, general, restrictive))
	}
	for pattern, handler := range map[string]http.HandlerFunc{
		"GET /api/v1/users/me": d.Auth.Me, "GET /api/v1/tasks": d.Tasks.GetTasks, "POST /api/v1/tasks": d.Tasks.CreateTask,
		"GET /api/v1/tasks/{id}": d.Tasks.GetTask, "PUT /api/v1/tasks/{id}": d.Tasks.Update, "PATCH /api/v1/tasks/{id}": d.Tasks.Update,
		"DELETE /api/v1/tasks/{id}": d.Tasks.Delete, "POST /api/v1/tasks/{id}/reminders": d.Tasks.Schedule, "GET /api/v1/jobs/{id}": d.Tasks.Job,
	} {
		mux.Handle(pattern, middleware.Chain(handler, general, authenticated))
	}

	chain := middleware.Chain(mux, middleware.RequestID, middleware.Observe(d.Registry, d.Log), middleware.Recover(d.Log),
		middleware.Secure, middleware.CORS(d.Config.Origins, d.Log), middleware.Limits(d.Config.MaxBody, d.Config.RequestTimeout))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Resolve the template before context middleware copies the request.
		_, r.Pattern = mux.Handler(r)
		chain.ServeHTTP(w, r)
	})
}

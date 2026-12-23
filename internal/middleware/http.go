package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/auth"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/prometheus/client_golang/prometheus"
)

type Middleware func(http.Handler) http.Handler

func Chain(handler http.Handler, wrappers ...Middleware) http.Handler {
	for i := len(wrappers) - 1; i >= 0; i-- {
		handler = wrappers[i](handler)
	}
	return handler
}

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := auth.RandomToken()
		if err != nil {
			http.Error(w, "internal server error", 500)
			return
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(utils.WithRequestID(r.Context(), id)))
	})
}

type recorder struct {
	http.ResponseWriter
	status, bytes int
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *recorder) WriteHeader(status int) {
	if status < 200 {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *recorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func Observe(reg prometheus.Registerer, log *slog.Logger) Middleware {
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "http_requests_total", Help: "HTTP requests by route and status."}, []string{"route", "status"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "http_request_duration_seconds", Help: "HTTP request duration."}, []string{"route"})
	failures := prometheus.NewCounter(prometheus.CounterOpts{Name: "http_errors_total", Help: "HTTP 4xx and 5xx responses."})
	active := prometheus.NewGauge(prometheus.GaugeOpts{Name: "http_active_requests", Help: "HTTP requests in progress."})
	reg.MustRegister(requests, duration, failures, active)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &recorder{ResponseWriter: w}
			active.Inc()
			defer func() {
				active.Dec()
				route := r.Pattern
				if route == "" {
					route = "unmatched"
				}
				status := rec.status
				if status == 0 {
					status = 200
				}
				elapsed := time.Since(start)
				requests.WithLabelValues(route, strconv.Itoa(status)).Inc()
				duration.WithLabelValues(route).Observe(elapsed.Seconds())
				if status >= 400 {
					failures.Inc()
				}
				log.InfoContext(r.Context(), "http request", "request_id", utils.RequestID(r.Context()), "method", r.Method,
					"route", route, "status", status, "bytes", rec.bytes, "duration", elapsed)
			}()
			next.ServeHTTP(rec, r)
		})
	}
}
func Recover(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if cause := recover(); cause != nil {
					log.ErrorContext(r.Context(), "handler panic", "request_id", utils.RequestID(r.Context()), "panic_type", fmt.Sprintf("%T", cause), "stack", string(debug.Stack()))
					if rec, ok := w.(*recorder); ok && rec.status != 0 {
						panic(http.ErrAbortHandler)
					}
					_ = utils.WriteJSON(w, 500, map[string]any{"error": map[string]string{"code": "internal_error", "message": "internal server error"}, "request_id": utils.RequestID(r.Context())})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
func Secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
func CORS(origins []string, log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")
			allowed := origin != "" && slices.Contains(origins, origin)
			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Expose-Headers", "Location, X-Request-ID, Retry-After")
			}
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				if !allowed {
					utils.WriteError(w, r, log, &utils.Problem{Status: 403, Code: "cors_denied", Message: "origin not allowed"})
					return
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key")
				w.WriteHeader(204)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
func Limits(body int64, timeout time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			r.Body = http.MaxBytesReader(w, r.Body, body)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type userKey struct{}

func UserID(ctx context.Context) int64 { id, _ := ctx.Value(userKey{}).(int64); return id }
func Authenticate(tokens *auth.Tokens, log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) > 4096 {
				utils.WriteError(w, r, log, utils.ErrUnauthorized)
				return
			}
			id, err := tokens.Verify(parts[1])
			if err != nil {
				utils.WriteError(w, r, log, utils.ErrUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, id)))
		})
	}
}

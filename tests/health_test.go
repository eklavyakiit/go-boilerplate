package tests

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/config"
	"github.com/eklavyakiit/go-boilerplate/internal/routes"
	"github.com/prometheus/client_golang/prometheus"
)

func TestHealth(t *testing.T) {
	handler := routes.New(routes.Dependencies{Config: config.Config{RequestTimeout: time.Second}, Log: slog.Default(), Registry: prometheus.NewRegistry()})
	for _, path := range []string{"/health", "/healthz"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != 200 || response.Body.String() != "{\"status\":\"ok\"}\n" {
			t.Fatalf("health: %d %q", response.Code, response.Body.String())
		}
		if response.Header().Get("Content-Type") != "application/json" || response.Header().Get("X-Request-ID") == "" {
			t.Fatal("missing response headers")
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/health", nil))
	if response.Code != 405 {
		t.Fatalf("method status: %d", response.Code)
	}
}

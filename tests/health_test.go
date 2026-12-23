package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eklavyakiit/go-boilerplate/internal/routes"
)

func TestHealth(t *testing.T) {
	handler := routes.New()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if response.Code != http.StatusOK || response.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("health response: status=%d body=%q", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("content type = %q, want application/json", got)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
}

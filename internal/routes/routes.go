package routes

import (
	"net/http"

	"github.com/eklavyakiit/go-boilerplate/internal/handlers"
)

func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handlers.Health)
	return mux
}

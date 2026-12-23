package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/utils"
)

func Health(w http.ResponseWriter, _ *http.Request) {
	_ = utils.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
func Ready(log *slog.Logger, checks ...func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		for _, check := range checks {
			if err := check(ctx); err != nil {
				log.WarnContext(ctx, "readiness check failed", "request_id", utils.RequestID(ctx))
				utils.WriteError(w, r, log, utils.ErrUnavailable)
				return
			}
		}
		_ = utils.WriteJSON(w, 200, map[string]string{"status": "ready"})
	}
}

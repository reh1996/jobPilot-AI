package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

type databasePinger interface {
	PingContext(context.Context) error
}

func NewHandler(db databasePinger) http.Handler {
	router := chi.NewRouter()
	router.Get("/healthz", health)
	router.Get("/readyz", readiness(db))
	return router
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": "api",
	})
}

func readiness(db databasePinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status":  "not_ready",
				"service": "api",
				"reason":  "database unavailable",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":   "ready",
			"service":  "api",
			"database": "ready",
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

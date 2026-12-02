package handler

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

// NewPing returns a database health check. A nil DB means the server is using
// a storage backend that does not require PostgreSQL, so it is healthy.
func NewPing(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			w.WriteHeader(http.StatusOK)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			http.Error(w, "database is unavailable", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
	}
}

// Package server собирает HTTP-маршруты сервиса.
package server

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"github.com/GritsyukLeonid/go-musthave-metrics/internal/handler"
	"github.com/GritsyukLeonid/go-musthave-metrics/internal/repository"
)

func NewRouter(store repository.Repository, logger *zap.Logger, databases ...*sql.DB) http.Handler {
	var db *sql.DB
	if len(databases) > 0 {
		db = databases[0]
	}
	return newRouter(store, logger, db, "")
}

func NewRouterWithKey(store repository.Repository, logger *zap.Logger, db *sql.DB, key string) http.Handler {
	return newRouter(store, logger, db, key)
}

func newRouter(store repository.Repository, logger *zap.Logger, db *sql.DB, key string) http.Handler {
	r := chi.NewRouter()
	r.Use(Logging(logger))
	// Response compression wraps signing; request decompression precedes verification.
	r.Use(GzipCompress)
	if key != "" {
		r.Use(HashResponseSHA256(key))
	}
	r.Use(GzipDecompress)
	if key != "" {
		r.Use(HashRequestSHA256(key))
	}

	r.Method(http.MethodGet, "/ping", handler.NewPing(db))
	// Legacy endpoints remain available for backward compatibility.
	r.Method(http.MethodPost, "/update/{type}/{name}/{value}", handler.NewUpdate(store))
	r.Method(http.MethodGet, "/value/{type}/{name}", handler.NewValue(store))
	updateJSON := handler.NewUpdateJSON(store)
	valueJSON := handler.NewValueJSON(store)
	r.Method(http.MethodPost, "/update", updateJSON)
	r.Method(http.MethodPost, "/update/", updateJSON)
	r.Method(http.MethodPost, "/updates/", handler.NewUpdates(store))
	r.Method(http.MethodPost, "/updates", handler.NewUpdates(store))
	r.Method(http.MethodPost, "/value", valueJSON)
	r.Method(http.MethodPost, "/value/", valueJSON)
	r.Method(http.MethodGet, "/", handler.NewList(store))
	return r
}

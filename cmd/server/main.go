package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"

	"github.com/GritsyukLeonid/go-musthave-metrics/internal/config"
	"github.com/GritsyukLeonid/go-musthave-metrics/internal/repository"
	"github.com/GritsyukLeonid/go-musthave-metrics/internal/server"
)

const exitUsage = 2

func main() {
	cfg, err := config.ParseServer(os.Args[1:])
	if err != nil {
		os.Exit(exitUsage)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(cfg config.Server) error {
	logger, err := zap.NewProduction()
	if err != nil {
		return err
	}
	defer logger.Sync()

	var store repository.Repository
	var db *sql.DB
	var fileStore *repository.FileStorage

	if cfg.DatabaseDSN != "" {
		var err error
		db, err = sql.Open("pgx", cfg.DatabaseDSN)
		if err != nil {
			return fmt.Errorf("open PostgreSQL connection: %w", err)
		}
		defer db.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			return fmt.Errorf("connect to PostgreSQL: %w", err)
		}
		var version int
		if err := db.QueryRowContext(ctx, "SHOW server_version_num").Scan(&version); err != nil {
			return fmt.Errorf("read PostgreSQL server version: %w", err)
		}
		if version < 100000 {
			return fmt.Errorf("PostgreSQL 10 or newer is required; server version number is %d", version)
		}

		sqlStore := repository.NewSQLStorage(db, logger)
		if err := sqlStore.Migrate(); err != nil {
			return fmt.Errorf("migrate PostgreSQL schema: %w", err)
		}
		store = sqlStore
	} else if cfg.FileStoragePath != "" {
		fileStore = repository.NewFileStorage(repository.NewMemStorage(), cfg.FileStoragePath, cfg.StoreInterval, logger)
		if cfg.Restore {
			if err := fileStore.Restore(); err != nil {
				return err
			}
		}
		store = fileStore
	} else {
		store = repository.NewMemStorage()
	}

	httpServer := &http.Server{Addr: cfg.Address, Handler: server.NewRouterWithKey(store, logger, db, cfg.Key)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if fileStore != nil {
		go fileStore.Run(ctx)
	}

	serverErr := make(chan error, 1)
	go func() { serverErr <- httpServer.ListenAndServe() }()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	if fileStore != nil {
		if err := fileStore.Save(); err != nil {
			return err
		}
	}
	return nil
}

package repository

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"syscall"
	"time"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgerrcode"
	"go.uber.org/zap"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type SQLStorage struct {
 db *sql.DB
 logger *zap.Logger
}

func NewSQLStorage(db *sql.DB, loggers ...*zap.Logger) *SQLStorage {
 logger := zap.NewNop()
 if len(loggers) != 0 && loggers[0] != nil { logger = loggers[0] }
 return &SQLStorage{db: db, logger: logger}
}

// retryPostgres retries transient connection errors and transaction rollbacks.
// The context also interrupts the backoff when the originating request is canceled.
func retryPostgres(ctx context.Context, operation func() error) error {
	return retryPostgresWithDelays(ctx, operation, []time.Duration{time.Second, 3 * time.Second, 5 * time.Second})
}

func retryPostgresWithDelays(ctx context.Context, operation func() error, delays []time.Duration) error {
	var err error
	for attempt := 0; attempt <= len(delays); attempt++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = operation(); err == nil {
			return nil
		}
		if !isPostgresTransportError(err) || attempt == len(delays) {
			return err
		}
		timer := time.NewTimer(delays[attempt])
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
	return err
}

func isPostgresTransportError(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		// Class 08: connection exception; Class 40: transaction rollback
		// (including serialization failures and deadlocks).
		return pgerrcode.IsConnectionException(pgErr.Code) || pgerrcode.IsTransactionRollback(pgErr.Code)
	}
	// The pgx driver may surface connection loss without a PostgreSQL ErrorResponse.
	return errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.EHOSTUNREACH) ||
		errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(err, syscall.ETIMEDOUT)
}

func (s *SQLStorage) UpdateGauge(name string, value float64) {
	if err := s.UpdateGaugeContext(context.Background(), name, value); err != nil {
		s.logger.Error("update gauge", zap.String("metric", name), zap.Error(err))
	}
}

func (s *SQLStorage) UpdateGaugeContext(ctx context.Context, name string, value float64) error {
	return retryPostgres(ctx, func() error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO metrics (name, type, gauge_value) VALUES ($1, 'gauge', $2)
			ON CONFLICT (name, type) DO UPDATE SET gauge_value = EXCLUDED.gauge_value`, name, value)
		return err
	})
}

func (s *SQLStorage) UpdateCounter(name string, delta int64) {
	if err := s.UpdateCounterContext(context.Background(), name, delta); err != nil {
		s.logger.Error("update counter", zap.String("metric", name), zap.Error(err))
	}
}

func (s *SQLStorage) UpdateCounterContext(ctx context.Context, name string, delta int64) error {
	return retryPostgres(ctx, func() error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO metrics (name, type, counter_value) VALUES ($1, 'counter', $2)
			ON CONFLICT (name, type) DO UPDATE SET counter_value = metrics.counter_value + EXCLUDED.counter_value`, name, delta)
		return err
	})
}

// UpdateBatch retries the whole transaction on connection failures and
// transaction rollbacks. Each retry starts a fresh transaction.
func (s *SQLStorage) UpdateBatch(metrics []models.Metrics) error {
	return s.UpdateBatchContext(context.Background(), metrics)
}

func (s *SQLStorage) UpdateBatchContext(ctx context.Context, metrics []models.Metrics) error {
	for _, m := range metrics {
		if err := validateMetric(m); err != nil {
			return err
		}
	}
	return retryPostgres(ctx, func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin metrics batch: %w", err)
		}
		defer tx.Rollback()
		for _, m := range metrics {
			switch m.MType {
			case models.Gauge:
				_, err = tx.ExecContext(ctx, `INSERT INTO metrics (name, type, gauge_value) VALUES ($1, 'gauge', $2)
					ON CONFLICT (name, type) DO UPDATE SET gauge_value = EXCLUDED.gauge_value`, m.ID, *m.Value)
			case models.Counter:
				_, err = tx.ExecContext(ctx, `INSERT INTO metrics (name, type, counter_value) VALUES ($1, 'counter', $2)
					ON CONFLICT (name, type) DO UPDATE SET counter_value = metrics.counter_value + EXCLUDED.counter_value`, m.ID, *m.Delta)
			}
			if err != nil {
				return fmt.Errorf("update metric %s: %w", m.ID, err)
			}
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit metrics batch: %w", err)
		}
		return nil
	})
}
func (s *SQLStorage) Gauge(name string) (float64, bool) {
	var value float64
	if err := s.db.QueryRow(`SELECT gauge_value FROM metrics WHERE name=$1 AND type='gauge'`, name).Scan(&value); err != nil {
		return 0, false
	}
	return value, true
}
func (s *SQLStorage) Counter(name string) (int64, bool) {
	var value int64
	if err := s.db.QueryRow(`SELECT counter_value FROM metrics WHERE name=$1 AND type='counter'`, name).Scan(&value); err != nil {
		return 0, false
	}
	return value, true
}
func (s *SQLStorage) Gauges() map[string]float64 {
	rows, err := s.db.Query(`SELECT name, gauge_value FROM metrics WHERE type='gauge'`)
	if err != nil {
		return map[string]float64{}
	}
	defer rows.Close()
	result := make(map[string]float64)
	for rows.Next() {
		var name string
		var value float64
		if rows.Scan(&name, &value) == nil {
			result[name] = value
		}
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("iterate gauge metrics", zap.Error(err))
	}
	return result
}
func (s *SQLStorage) Counters() map[string]int64 {
	rows, err := s.db.Query(`SELECT name, counter_value FROM metrics WHERE type='counter'`)
	if err != nil {
		return map[string]int64{}
	}
	defer rows.Close()
	result := make(map[string]int64)
	for rows.Next() {
		var name string
		var value int64
		if rows.Scan(&name, &value) == nil {
			result[name] = value
		}
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("iterate counter metrics", zap.Error(err))
	}
	return result
}
func (s *SQLStorage) Migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	var applied bool
	if err := s.db.QueryRow("SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=1)").Scan(&applied); err != nil {
		return fmt.Errorf("check migration version: %w", err)
	}
	if applied {
		return nil
	}
	script, err := migrationFiles.ReadFile("migrations/000001_create_metrics.up.sql")
	if err != nil {
		return fmt.Errorf("read metrics migration: %w", err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin metrics migration: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(string(script)); err != nil {
		return fmt.Errorf("apply metrics migration: %w", err)
	}
	if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (1)"); err != nil {
		return fmt.Errorf("record migration version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit metrics migration: %w", err)
	}
	return nil
}

var _ Repository = (*SQLStorage)(nil)
var _ BatchUpdater = (*SQLStorage)(nil)
var _ MetricContextUpdater = (*SQLStorage)(nil)
var _ BatchContextUpdater = (*SQLStorage)(nil)

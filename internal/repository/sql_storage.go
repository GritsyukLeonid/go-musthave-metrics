package repository

import (
	"database/sql"
	"embed"
	"fmt"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type SQLStorage struct { db *sql.DB }
func NewSQLStorage(db *sql.DB) *SQLStorage { return &SQLStorage{db: db} }

func (s *SQLStorage) UpdateGauge(name string, value float64) {
	_, _ = s.db.Exec(`INSERT INTO metrics (name, type, gauge_value) VALUES ($1, 'gauge', $2)
		ON CONFLICT (name, type) DO UPDATE SET gauge_value = EXCLUDED.gauge_value`, name, value)
}
func (s *SQLStorage) UpdateCounter(name string, delta int64) {
	_, _ = s.db.Exec(`INSERT INTO metrics (name, type, counter_value) VALUES ($1, 'counter', $2)
		ON CONFLICT (name, type) DO UPDATE SET counter_value = metrics.counter_value + EXCLUDED.counter_value`, name, delta)
}

// UpdateBatch writes the whole batch in one transaction. PostgreSQL's atomic
// upsert expression prevents lost counter increments under concurrent requests.
func (s *SQLStorage) UpdateBatch(metrics []models.Metrics) error {
	for _, m := range metrics { if err := validateMetric(m); err != nil { return err } }
	tx, err := s.db.Begin()
	if err != nil { return fmt.Errorf("begin metrics batch: %w", err) }
	defer tx.Rollback()
	for _, m := range metrics {
		switch m.MType {
		case models.Gauge:
			_, err = tx.Exec(`INSERT INTO metrics (name, type, gauge_value) VALUES ($1, 'gauge', $2)
				ON CONFLICT (name, type) DO UPDATE SET gauge_value = EXCLUDED.gauge_value`, m.ID, *m.Value)
		case models.Counter:
			_, err = tx.Exec(`INSERT INTO metrics (name, type, counter_value) VALUES ($1, 'counter', $2)
				ON CONFLICT (name, type) DO UPDATE SET counter_value = metrics.counter_value + EXCLUDED.counter_value`, m.ID, *m.Delta)
		}
		if err != nil { return fmt.Errorf("update metric %s: %w", m.ID, err) }
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit metrics batch: %w", err) }
	return nil
}
func (s *SQLStorage) Gauge(name string) (float64, bool) {
	var value float64
	if err := s.db.QueryRow(`SELECT gauge_value FROM metrics WHERE name=$1 AND type='gauge'`, name).Scan(&value); err != nil { return 0, false }
	return value, true
}
func (s *SQLStorage) Counter(name string) (int64, bool) {
	var value int64
	if err := s.db.QueryRow(`SELECT counter_value FROM metrics WHERE name=$1 AND type='counter'`, name).Scan(&value); err != nil { return 0, false }
	return value, true
}
func (s *SQLStorage) Gauges() map[string]float64 {
	rows, err := s.db.Query(`SELECT name, gauge_value FROM metrics WHERE type='gauge'`)
	if err != nil { return map[string]float64{} }; defer rows.Close()
	result := make(map[string]float64)
	for rows.Next() { var name string; var value float64; if rows.Scan(&name, &value) == nil { result[name] = value } }
	return result
}
func (s *SQLStorage) Counters() map[string]int64 {
	rows, err := s.db.Query(`SELECT name, counter_value FROM metrics WHERE type='counter'`)
	if err != nil { return map[string]int64{} }; defer rows.Close()
	result := make(map[string]int64)
	for rows.Next() { var name string; var value int64; if rows.Scan(&name, &value) == nil { result[name] = value } }
	return result
}
func (s *SQLStorage) Migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`); err != nil { return fmt.Errorf("create schema_migrations: %w", err) }
	var applied bool
	if err := s.db.QueryRow("SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=1)").Scan(&applied); err != nil { return fmt.Errorf("check migration version: %w", err) }
	if applied { return nil }
	script, err := migrationFiles.ReadFile("migrations/000001_create_metrics.up.sql")
	if err != nil { return fmt.Errorf("read metrics migration: %w", err) }
	tx, err := s.db.Begin()
	if err != nil { return fmt.Errorf("begin metrics migration: %w", err) }
	defer tx.Rollback()
	if _, err := tx.Exec(string(script)); err != nil { return fmt.Errorf("apply metrics migration: %w", err) }
	if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (1)"); err != nil { return fmt.Errorf("record migration version: %w", err) }
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit metrics migration: %w", err) }
	return nil
}
var _ Repository = (*SQLStorage)(nil)
var _ BatchUpdater = (*SQLStorage)(nil)

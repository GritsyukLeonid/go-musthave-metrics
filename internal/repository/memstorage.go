package repository

import (
	"context"
	"fmt"
	"maps"
	"sync"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
)

type Repository interface {
	UpdateGauge(name string, value float64)
	UpdateCounter(name string, delta int64)
	Gauge(name string) (float64, bool)
	Counter(name string) (int64, bool)
	Gauges() map[string]float64
	Counters() map[string]int64
}

// MetricContextUpdater lets handlers propagate cancellation into single-metric updates.
type MetricContextUpdater interface {
	UpdateGaugeContext(ctx context.Context, name string, value float64) error
	UpdateCounterContext(ctx context.Context, name string, delta int64) error
}

// BatchContextUpdater lets batch handlers propagate cancellation into storage operations.
type BatchContextUpdater interface {
	UpdateBatchContext(ctx context.Context, metrics []models.Metrics) error
}

type BatchUpdater interface {
	UpdateBatch(metrics []models.Metrics) error
}

type MemStorage struct {
	mu       sync.RWMutex
	gauges   map[string]float64
	counters map[string]int64
}

func NewMemStorage() *MemStorage {
	return &MemStorage{gauges: make(map[string]float64), counters: make(map[string]int64)}
}
func (s *MemStorage) UpdateGauge(name string, value float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gauges[name] = value
}
func (s *MemStorage) UpdateCounter(name string, delta int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counters[name] += delta
}

func (s *MemStorage) UpdateGaugeContext(ctx context.Context, name string, value float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.UpdateGauge(name, value)
	return nil
}

func (s *MemStorage) UpdateCounterContext(ctx context.Context, name string, delta int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.UpdateCounter(name, delta)
	return nil
}

func (s *MemStorage) UpdateBatchContext(ctx context.Context, metrics []models.Metrics) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.UpdateBatch(metrics)
}

// UpdateBatch validates all metrics first, then updates both maps under one lock.
func (s *MemStorage) UpdateBatch(metrics []models.Metrics) error {
	for _, m := range metrics {
		if err := validateMetric(m); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range metrics {
		switch m.MType {
		case models.Gauge:
			s.gauges[m.ID] = *m.Value
		case models.Counter:
			s.counters[m.ID] += *m.Delta
		}
	}
	return nil
}
func validateMetric(m models.Metrics) error {
	if m.ID == "" {
		return fmt.Errorf("metric name is required")
	}
	switch m.MType {
	case models.Gauge:
		if m.Value == nil {
			return fmt.Errorf("gauge value is required")
		}
	case models.Counter:
		if m.Delta == nil {
			return fmt.Errorf("counter delta is required")
		}
	default:
		return fmt.Errorf("unknown metric type: %s", m.MType)
	}
	return nil
}
func (s *MemStorage) Gauge(name string) (float64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.gauges[name]
	return v, ok
}
func (s *MemStorage) Counter(name string) (int64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.counters[name]
	return v, ok
}
func (s *MemStorage) Gauges() map[string]float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return maps.Clone(s.gauges)
}
func (s *MemStorage) Counters() map[string]int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return maps.Clone(s.counters)
}

var _ Repository = (*MemStorage)(nil)
var _ BatchUpdater = (*MemStorage)(nil)
var _ MetricContextUpdater = (*MemStorage)(nil)
var _ BatchContextUpdater = (*MemStorage)(nil)

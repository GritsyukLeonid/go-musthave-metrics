package handler

import (
	"encoding/json"
	"fmt"
	"net/http"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
	"github.com/GritsyukLeonid/go-musthave-metrics/internal/repository"
)

type Updates struct{ store repository.Repository }

func NewUpdates(store repository.Repository) *Updates { return &Updates{store: store} }

func (h *Updates) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var metrics []models.Metrics
	if err := json.NewDecoder(r.Body).Decode(&metrics); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if len(metrics) == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	for _, m := range metrics {
		if err := validateBatchMetric(m); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if batch, ok := h.store.(repository.BatchContextUpdater); ok {
		if err := batch.UpdateBatchContext(r.Context(), metrics); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else if batch, ok := h.store.(repository.BatchUpdater); ok {
		if err := batch.UpdateBatch(metrics); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		// Preserve compatibility with Repository implementations without batch support.
		for _, m := range metrics {
			switch m.MType {
			case models.Gauge:
				h.store.UpdateGauge(m.ID, *m.Value)
			case models.Counter:
				h.store.UpdateCounter(m.ID, *m.Delta)
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}
func validateBatchMetric(m models.Metrics) error {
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

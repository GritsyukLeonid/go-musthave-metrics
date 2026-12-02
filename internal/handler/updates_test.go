package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
	"github.com/GritsyukLeonid/go-musthave-metrics/internal/repository"
)

func TestUpdatesServeHTTP(t *testing.T) {
	value := 12.5
	delta := int64(4)
	metrics := []models.Metrics{
		{ID: "Alloc", MType: models.Gauge, Value: &value},
		{ID: "PollCount", MType: models.Counter, Delta: &delta},
	}
	body, _ := json.Marshal(metrics)
	store := repository.NewMemStorage()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/updates/", bytes.NewReader(body))
	NewUpdates(store).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got, ok := store.Gauge("Alloc"); !ok || got != value {
		t.Errorf("gauge = %v, %v", got, ok)
	}
	if got, ok := store.Counter("PollCount"); !ok || got != delta {
		t.Errorf("counter = %v, %v", got, ok)
	}
}

func TestUpdatesRejectsWholeInvalidBatch(t *testing.T) {
	value := 1.0
	metrics := []models.Metrics{
		{ID: "Alloc", MType: models.Gauge, Value: &value},
		{ID: "broken", MType: models.Counter},
	}
	body, _ := json.Marshal(metrics)
	store := repository.NewMemStorage()
	rec := httptest.NewRecorder()
	NewUpdates(store).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/updates/", bytes.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if _, ok := store.Gauge("Alloc"); ok {
		t.Fatal("valid prefix of invalid batch was stored")
	}
}

func TestUpdatesAcceptsEmptyBatch(t *testing.T) {
	rec := httptest.NewRecorder()
	NewUpdates(repository.NewMemStorage()).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/updates/", bytes.NewBufferString("[]")))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

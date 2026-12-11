package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GritsyukLeonid/go-musthave-metrics/internal/hashutil"
)

func TestHashSHA256(t *testing.T) {
	const key = "secret"
	body := "{\"test\":true}"
	handler := HashSHA256(key)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("response"))
	}))

	tests := []struct {
		name      string
		signature string
		want      int
	}{
		{name: "valid", signature: hashutil.Hash([]byte(body), key), want: http.StatusOK},
		{name: "invalid", signature: "wrong", want: http.StatusBadRequest},
		{name: "missing", signature: "", want: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			if tt.signature != "" {
				req.Header.Set("HashSHA256", tt.signature)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if got, want := rec.Header().Get("HashSHA256"), hashutil.Hash(rec.Body.Bytes(), key); got != want {
				t.Fatalf("response hash = %q, want %q", got, want)
			}
		})
	}
}

func TestHashSHA256Disabled(t *testing.T) {
	called := false
	h := HashSHA256("")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !called || rec.Header().Get("HashSHA256") != "" {
		t.Fatal("hash middleware should be disabled without key")
	}
}

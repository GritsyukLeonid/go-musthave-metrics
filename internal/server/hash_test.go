package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GritsyukLeonid/go-musthave-metrics/internal/hashutil"
)

func TestHashRequestSHA256(t *testing.T) {
	const key = "secret"
	body := `{"test":true}`
	called := false
	handler := HashRequestSHA256(key)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		got, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if string(got) != body {
			t.Errorf("request body = %q, want %q", got, body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	tests := []struct {
		name      string
		signature string
		want      int
		wantCall  bool
	}{
		{name: "valid", signature: hashutil.Hash([]byte(body), key), want: http.StatusNoContent, wantCall: true},
		{name: "invalid", signature: "wrong", want: http.StatusBadRequest},
		{name: "missing", signature: "", want: http.StatusNoContent, wantCall: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called = false
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			if tt.signature != "" {
				req.Header.Set("HashSHA256", tt.signature)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if called != tt.wantCall {
				t.Fatalf("handler called = %v, want %v", called, tt.wantCall)
			}
		})
	}
}

func TestHashResponseSHA256(t *testing.T) {
	const key = "secret"
	body := []byte("response body")
	handler := HashResponseSHA256(key)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(body)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if got, want := rec.Header().Get("HashSHA256"), hashutil.Hash(body, key); got != want {
		t.Fatalf("response hash = %q, want %q", got, want)
	}
}

func TestHashResponseSHA256WithGzip(t *testing.T) {
	const key = "secret"
	body := []byte(`{"ok":true}`)
	handler := HashResponseSHA256(key)(GzipCompress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", rec.Header().Get("Content-Encoding"))
	}
	if got, want := rec.Header().Get("HashSHA256"), hashutil.Hash(body, key); got != want {
		t.Fatalf("response hash = %q, want hash of uncompressed body %q", got, want)
	}
	zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	plain, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		t.Fatalf("read gzip response: %v", err)
	}
	if !bytes.Equal(plain, body) {
		t.Fatalf("decompressed response = %q, want %q", plain, body)
	}
}

func TestHashResponseSHA256SignsGzipErrors(t *testing.T) {
	const key = "secret"
	handler := HashResponseSHA256(key)(GzipDecompress(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not be called for invalid gzip")
	})))
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("not gzip"))
	req.Header.Set("Content-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if got, want := rec.Header().Get("HashSHA256"), hashutil.Hash(rec.Body.Bytes(), key); got != want {
		t.Fatalf("error response hash = %q, want %q", got, want)
	}
}

func TestHashMiddlewareDisabled(t *testing.T) {
	called := false
	h := HashResponseSHA256("")(HashRequestSHA256("")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !called || rec.Header().Get("HashSHA256") != "" {
		t.Fatal("hash middleware should be disabled without key")
	}
}

func TestHashMiddlewareWithGzipRequest(t *testing.T) {
	const key = "secret"
	body := []byte(`{"test":true}`)
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	if _, err := zw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	called := false
	handler := HashResponseSHA256(key)(GzipDecompress(HashRequestSHA256(key)(GzipCompress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		got, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read decompressed request: %v", err)
		}
		if !bytes.Equal(got, body) {
			t.Errorf("request body = %q, want %q", got, body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})))))

	req := httptest.NewRequest(http.MethodPost, "/", &compressed)
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HashSHA256", hashutil.Hash(body, key))
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !called {
		t.Fatal("handler was not called")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got, want := rec.Header().Get("HashSHA256"), hashutil.Hash([]byte(`{"ok":true}`), key); got != want {
		t.Fatalf("response hash = %q, want %q", got, want)
	}
}

func TestHashMiddlewareRejectsInvalidSignatureAndSignsError(t *testing.T) {
	const key = "secret"
	called := false
	handler := HashResponseSHA256(key)(HashRequestSHA256(key)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	})))
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("payload"))
	req.Header.Set("HashSHA256", "invalid")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if called {
		t.Fatal("handler was called for an invalid signature")
	}
	if got, want := rec.Header().Get("HashSHA256"), hashutil.Hash(rec.Body.Bytes(), key); got != want {
		t.Fatalf("error response hash = %q, want %q", got, want)
	}
}

package server

import (
	"bytes"
	"crypto/subtle"
	"io"
	"net/http"

	"github.com/GritsyukLeonid/go-musthave-metrics/internal/hashutil"
)

func HashSHA256(key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}

			originalBody := r.Body
			body, err := io.ReadAll(originalBody)
			_ = originalBody.Close()
			if err != nil {
				writeHashError(w, http.StatusBadRequest, "cannot read request body\n", key)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))

			expected := hashutil.Hash(body, key)
			provided := r.Header.Get("HashSHA256")
			if len(provided) != len(expected) || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
				writeHashError(w, http.StatusBadRequest, "invalid HashSHA256\n", key)
				return
			}

			buffered := &hashResponseWriter{header: w.Header()}
			next.ServeHTTP(buffered, r)
			if buffered.status == 0 {
				buffered.status = http.StatusOK
			}
			w.Header().Set("HashSHA256", hashutil.Hash(buffered.body.Bytes(), key))
			w.WriteHeader(buffered.status)
			_, _ = w.Write(buffered.body.Bytes())
		})
	}
}

func writeHashError(w http.ResponseWriter, status int, message, key string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("HashSHA256", hashutil.Hash([]byte(message), key))
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message)
}

type hashResponseWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *hashResponseWriter) Header() http.Header { return w.header }

func (w *hashResponseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *hashResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(body)
}

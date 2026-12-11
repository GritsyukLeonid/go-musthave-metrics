package server

import (
	"bytes"
	"compress/gzip"
	"crypto/subtle"
	"io"
	"net/http"
	"strings"

	"github.com/GritsyukLeonid/go-musthave-metrics/internal/hashutil"
)

// HashRequestSHA256 checks the signature of the request body.
// It must be installed after request decompression middleware.
func HashRequestSHA256(key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}

			body, err := io.ReadAll(r.Body)
			if r.Body != nil {
				_ = r.Body.Close()
			}
			if err != nil {
				http.Error(w, "cannot read request body", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))

			provided := r.Header.Get("HashSHA256")
			if provided != "" {
				expected := hashutil.Hash(body, key)
				if len(provided) != len(expected) || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
					http.Error(w, "invalid HashSHA256", http.StatusBadRequest)
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// HashResponseSHA256 signs the response representation before optional gzip compression.
// It wraps response compression and hashes the decompressed representation when gzip is used.
func HashResponseSHA256(key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}

			buffered := &hashResponseWriter{header: w.Header()}
			next.ServeHTTP(buffered, r)

			if buffered.status == 0 {
				buffered.status = http.StatusOK
			}
			responseBody := buffered.body.Bytes()
			if strings.EqualFold(w.Header().Get("Content-Encoding"), "gzip") {
				reader, err := gzip.NewReader(bytes.NewReader(responseBody))
				if err == nil {
					if decompressed, readErr := io.ReadAll(reader); readErr == nil {
						responseBody = decompressed
					}
					_ = reader.Close()
				}
			}
			w.Header().Set("HashSHA256", hashutil.Hash(responseBody, key))
			w.WriteHeader(buffered.status)
			_, _ = w.Write(buffered.body.Bytes())
		})
	}
}

type hashResponseWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *hashResponseWriter) Header() http.Header {
	return w.header
}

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

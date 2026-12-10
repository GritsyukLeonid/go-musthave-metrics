package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsPostgresTransportError(t *testing.T) {
	tests := []struct {
		name string
		code string
		want bool
	}{
		{name: "connection exception", code: "08006", want: true},
		{name: "connection does not exist", code: "08003", want: true},
		{name: "unique violation is not transport", code: "23505", want: false},
		{name: "syntax error is not transport", code: "42601", want: false},
		{name: "serialization failure is retriable", code: "40001", want: true},
		{name: "deadlock is retriable", code: "40P01", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isPostgresTransportError(&pgconn.PgError{Code: tt.code})
			if got != tt.want {
				t.Fatalf("isPostgresTransportError(%s) = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}

func TestRetryPostgresRetriesAndStops(t *testing.T) {
	attempts := 0
	err := retryPostgresWithDelays(context.Background(), func() error {
		attempts++
		if attempts < 3 {
			return &pgconn.PgError{Code: "40001"}
		}
		return nil
	}, []time.Duration{0, 0, 0})
	if err != nil {
		t.Fatalf("retryPostgresWithDelays() error = %v", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

func TestRetryPostgresReturnsErrorAfterMaximumAttempts(t *testing.T) {
	attempts := 0
	want := &pgconn.PgError{Code: "08006", Message: "connection failure"}
	err := retryPostgresWithDelays(context.Background(), func() error {
		attempts++
		return want
	}, []time.Duration{0, 0, 0})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
	if attempts != 4 {
		t.Fatalf("attempts = %d, want 4", attempts)
	}
}

func TestRetryPostgresDoesNotRetryNonRetriableError(t *testing.T) {
	attempts := 0
	want := &pgconn.PgError{Code: "23505", Message: "unique violation"}
	err := retryPostgresWithDelays(context.Background(), func() error {
		attempts++
		return want
	}, []time.Duration{0, 0, 0})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

func TestRetryPostgresStopsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	attempts := 0
	err := retryPostgresWithDelays(ctx, func() error {
		attempts++
		return &pgconn.PgError{Code: "08006", Message: "connection failure"}
	}, []time.Duration{0, 0, 0})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if attempts != 0 {
		t.Fatalf("attempts = %d, want 0", attempts)
	}
}

package agent

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

type temporaryTestError struct{}

func (temporaryTestError) Error() string   { return "temporary transport failure" }
func (temporaryTestError) Timeout() bool   { return true }
func (temporaryTestError) Temporary() bool { return true }

func TestRetryTransportRetriesTemporaryErrors(t *testing.T) {
	attempts := 0
	err := retryTransportWithDelays(context.Background(), func() error {
		attempts++
		if attempts < 3 {
			return temporaryTestError{}
		}
		return nil
	}, []time.Duration{0, 0, 0})
	if err != nil {
		t.Fatalf("retryTransport() error = %v", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

func TestRetryTransportReturnsErrorAfterMaximumAttempts(t *testing.T) {
	attempts := 0
	err := retryTransportWithDelays(context.Background(), func() error {
		attempts++
		return temporaryTestError{}
	}, []time.Duration{0, 0, 0})
	if err == nil {
		t.Fatal("retryTransport() error = nil, want transport error")
	}
	if attempts != 4 {
		t.Fatalf("attempts = %d, want 4", attempts)
	}
}

func TestRetryTransportDoesNotRetryPermanentErrors(t *testing.T) {
	want := errors.New("bad request")
	attempts := 0
	err := retryTransportWithDelays(context.Background(), func() error { attempts++; return want }, []time.Duration{0, 0, 0})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

func TestRetryTransportStopsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	attempts := 0
	err := retryTransportWithDelays(ctx, func() error {
		attempts++
		return &net.OpError{Op: "dial", Net: "tcp", Err: temporaryTestError{}}
	}, []time.Duration{0, 0, 0})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

package agent

import (
	"context"
	"errors"
	"net"
	"time"
)

var retryDelays = [...]time.Duration{time.Second, 3 * time.Second, 5 * time.Second}

// retryTransport performs the initial attempt and up to three retries.
// Only connection/transport failures are retried; application errors are returned.
func retryTransport(ctx context.Context, operation func() error) error {
	return retryTransportWithDelays(ctx, operation, retryDelays[:])
}

func retryTransportWithDelays(ctx context.Context, operation func() error, delays []time.Duration) error {
	var err error
	for attempt := 0; attempt <= len(delays); attempt++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = operation(); err == nil {
			return nil
		}
		if !isRetriableTransportError(err) || attempt == len(delays) {
			return err
		}
		timer := time.NewTimer(delays[attempt])
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
	return err
}

func isRetriableTransportError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// Package retry provides retry logic with exponential backoff and jitter.
package retry

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// Clock interface allows for testable time operations.
type Clock interface {
	Now() time.Time
	Sleep(d time.Duration)
}

// RealClock implements Clock using real time operations.
type RealClock struct{}

// Now returns the current time.
func (RealClock) Now() time.Time {
	return time.Now()
}

// Sleep pauses execution for the given duration.
func (RealClock) Sleep(d time.Duration) {
	time.Sleep(d)
}

// Options configures retry behavior.
type Options struct {
	// MaxAttempts is the maximum number of attempts (including the initial attempt).
	// Default is 3.
	MaxAttempts int

	// BaseDelay is the initial delay between retries.
	// Default is 100ms.
	BaseDelay time.Duration

	// MaxDelay is the maximum delay between retries.
	// Default is 30 seconds.
	MaxDelay time.Duration

	// Multiplier is the exponential backoff multiplier.
	// Default is 2.0.
	Multiplier float64

	// Jitter is the maximum jitter factor (0.0 to 1.0).
	// Default is 0.1 (10% jitter). Use -1 to get the default value.
	Jitter float64

	// Clock is the clock implementation to use for timing operations.
	// Defaults to RealClock if not set.
	Clock Clock

	// IsRetryable determines if an error should be retried.
	// If nil, uses the default retry logic.
	IsRetryable func(error) bool
}

// setDefaults sets default values for unspecified options.
func (o *Options) setDefaults() {
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 3
	}
	if o.BaseDelay <= 0 {
		o.BaseDelay = 100 * time.Millisecond
	}
	if o.MaxDelay <= 0 {
		o.MaxDelay = 30 * time.Second
	}
	if o.Multiplier <= 0 {
		o.Multiplier = 2.0
	}
	if o.Jitter < 0 {
		o.Jitter = 0.1
	}
	if o.Clock == nil {
		o.Clock = RealClock{}
	}
	if o.IsRetryable == nil {
		o.IsRetryable = defaultIsRetryable
	}
}

// defaultIsRetryable determines if an error should be retried.
// It considers ErrTransient and temporary errors as retryable.
func defaultIsRetryable(err error) bool {
	if err == nil {
		return false
	}

	// Check for ErrTransient
	if errors.Is(err, omnistore.ErrTransient) {
		return true
	}

	// Check for omnistore.Error with Temporary flag
	if omnistoreErr := omnistore.AsErr(err); omnistoreErr != nil {
		return omnistoreErr.Temporary
	}

	// Check for context cancellation/timeout - these should not be retried
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	return false
}

// calculateDelay calculates the delay for the given attempt with exponential backoff and jitter.
func (o *Options) calculateDelay(attempt int) time.Duration {
	if attempt <= 0 {
		return 0
	}

	// Calculate exponential backoff
	delay := float64(o.BaseDelay) * math.Pow(o.Multiplier, float64(attempt-1))

	// Cap at maximum delay
	if delay > float64(o.MaxDelay) {
		delay = float64(o.MaxDelay)
	}

	// Add jitter
	if o.Jitter > 0 {
		jitterRange := delay * o.Jitter
		jitter := (rand.Float64() - 0.5) * 2 * jitterRange // Range: [-jitterRange, +jitterRange]
		delay += jitter
	}

	// Ensure non-negative delay
	if delay < 0 {
		delay = 0
	}

	return time.Duration(delay)
}

// Do executes the operation with retry logic.
// It retries the operation if it fails with a retryable error,
// using exponential backoff with jitter between attempts.
// The operation is cancelled if the context is cancelled or times out.
func Do(ctx context.Context, op func() error, opts Options) error {
	opts.setDefaults()

	var lastErr error

	for attempt := 1; attempt <= opts.MaxAttempts; attempt++ {
		// Check if context is already cancelled before attempting
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return lastErr
			}
			return ctx.Err()
		default:
		}

		// Execute the operation
		err := op()
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Check if we should retry this error
		if !opts.IsRetryable(err) {
			return err
		}

		// Don't sleep after the last attempt
		if attempt >= opts.MaxAttempts {
			break
		}

		// Calculate delay for this attempt
		delay := opts.calculateDelay(attempt)

		// Sleep with context cancellation awareness
		if delay > 0 {
			// Create a channel to signal when sleep is done
			done := make(chan struct{})
			go func() {
				opts.Clock.Sleep(delay)
				close(done)
			}()

			select {
			case <-ctx.Done():
				return lastErr
			case <-done:
				// Continue to next attempt
			}
		}
	}

	return lastErr
}

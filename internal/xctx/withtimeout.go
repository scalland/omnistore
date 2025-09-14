package xctx

import (
	"context"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// WithSoftTimeout creates a context with a timeout that converts context.DeadlineExceeded
// errors to omnistore.ErrCanceled. This provides a more user-friendly error when operations
// are canceled due to timeouts.
//
// The returned cancel function should be called to release resources when the operation
// completes or is no longer needed.
//
// Example usage:
//
//	ctx, cancel := xctx.WithSoftTimeout(ctx, 30*time.Second)
//	defer cancel()
//
//	result, err := someOperation(ctx)
//	if err != nil {
//	    if errors.Is(err, omnistore.ErrCanceled) {
//	        // Handle timeout/cancellation
//	    }
//	}
func WithSoftTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)

	// Create a wrapped cancel function that converts deadline exceeded to ErrCanceled
	wrappedCancel := func() {
		cancel()
	}

	return &softTimeoutContext{
		Context: timeoutCtx,
	}, wrappedCancel
}

// softTimeoutContext wraps a context to convert deadline exceeded errors
type softTimeoutContext struct {
	context.Context
}

// Err returns the context error, converting context.DeadlineExceeded to omnistore.ErrCanceled
func (s *softTimeoutContext) Err() error {
	err := s.Context.Err()
	if err == context.DeadlineExceeded {
		return &omnistore.Error{
			Op:  "timeout",
			Err: omnistore.ErrCanceled,
		}
	}
	if err == context.Canceled {
		return &omnistore.Error{
			Op:  "canceled",
			Err: omnistore.ErrCanceled,
		}
	}
	return err
}

// ConvertContextError is a helper function that converts context errors to omnistore errors.
// This can be used to wrap any error returned from operations that might fail due to context
// cancellation or timeout.
func ConvertContextError(err error, op string) error {
	if err == nil {
		return nil
	}

	if err == context.DeadlineExceeded {
		return &omnistore.Error{
			Op:  op,
			Err: omnistore.ErrCanceled,
		}
	}

	if err == context.Canceled {
		return &omnistore.Error{
			Op:  op,
			Err: omnistore.ErrCanceled,
		}
	}

	return err
}

package omnistore

import (
	"errors"
	"fmt"
	"time"
)

// Sentinel errors for common error conditions.
var (
	// ErrNotFound indicates that the requested object was not found.
	ErrNotFound = errors.New("object not found")

	// ErrAlreadyExists indicates that an object already exists when it shouldn't.
	ErrAlreadyExists = errors.New("object already exists")

	// ErrPreconditionFailed indicates that a precondition for the operation was not met.
	ErrPreconditionFailed = errors.New("precondition failed")

	// ErrUnauthorized indicates that the request lacks valid authentication credentials.
	ErrUnauthorized = errors.New("unauthorized")

	// ErrForbidden indicates that the request is understood but access is forbidden.
	ErrForbidden = errors.New("forbidden")

	// ErrQuotaExceeded indicates that a quota or limit has been exceeded.
	ErrQuotaExceeded = errors.New("quota exceeded")

	// ErrCanceled indicates that the operation was canceled.
	ErrCanceled = errors.New("operation canceled")

	// ErrTransient indicates a temporary error that may succeed if retried.
	ErrTransient = errors.New("transient error")
)

// Error represents an omnistore operation error with context.
type Error struct {
	// Op is the operation that caused the error (e.g., "Put", "Get", "Delete").
	Op string

	// Bucket is the bucket name where the error occurred.
	Bucket string

	// Key is the object key where the error occurred.
	Key string

	// Err is the underlying error that occurred.
	Err error

	// Temporary indicates whether the error is temporary and the operation might succeed if retried.
	Temporary bool

	// RetryAfter suggests how long to wait before retrying the operation.
	// Only meaningful when Temporary is true.
	RetryAfter time.Duration
}

// Error returns a string representation of the error.
func (e *Error) Error() string {
	if e.Bucket != "" && e.Key != "" {
		return fmt.Sprintf("omnistore: %s %s/%s: %v", e.Op, e.Bucket, e.Key, e.Err)
	}
	if e.Bucket != "" {
		return fmt.Sprintf("omnistore: %s %s: %v", e.Op, e.Bucket, e.Err)
	}
	if e.Op != "" {
		return fmt.Sprintf("omnistore: %s: %v", e.Op, e.Err)
	}
	return fmt.Sprintf("omnistore: %v", e.Err)
}

// Unwrap returns the underlying error.
func (e *Error) Unwrap() error {
	return e.Err
}

// AsErr attempts to convert an error to an *Error.
// If the error is already an *Error, it returns it directly.
// If the error can be unwrapped to an *Error, it returns that.
// Otherwise, it returns nil.
func AsErr(err error) *Error {
	var omnistoreErr *Error
	if errors.As(err, &omnistoreErr) {
		return omnistoreErr
	}
	return nil
}

// Is reports whether err matches target using errors.Is semantics.
// This is a convenience function that wraps errors.Is.
func Is(err, target error) bool {
	return errors.Is(err, target)
}

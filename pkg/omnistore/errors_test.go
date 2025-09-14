package omnistore

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestSentinelErrors(t *testing.T) {
	sentinelErrors := []error{
		ErrNotFound,
		ErrAlreadyExists,
		ErrPreconditionFailed,
		ErrUnauthorized,
		ErrForbidden,
		ErrQuotaExceeded,
		ErrCanceled,
		ErrTransient,
	}

	for _, err := range sentinelErrors {
		if err == nil {
			t.Errorf("sentinel error should not be nil")
		}
		if err.Error() == "" {
			t.Errorf("sentinel error should have a non-empty message")
		}
	}
}

func TestError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *Error
		expected string
	}{
		{
			name: "full context",
			err: &Error{
				Op:     "Put",
				Bucket: "test-bucket",
				Key:    "test-key",
				Err:    ErrNotFound,
			},
			expected: "omnistore: Put test-bucket/test-key: object not found",
		},
		{
			name: "bucket only",
			err: &Error{
				Op:     "List",
				Bucket: "test-bucket",
				Err:    ErrForbidden,
			},
			expected: "omnistore: List test-bucket: forbidden",
		},
		{
			name: "operation only",
			err: &Error{
				Op:  "Connect",
				Err: ErrUnauthorized,
			},
			expected: "omnistore: Connect: unauthorized",
		},
		{
			name: "minimal error",
			err: &Error{
				Err: ErrTransient,
			},
			expected: "omnistore: transient error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.expected {
				t.Errorf("Error.Error() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestError_Unwrap(t *testing.T) {
	underlyingErr := errors.New("underlying error")
	omnistoreErr := &Error{
		Op:     "Get",
		Bucket: "bucket",
		Key:    "key",
		Err:    underlyingErr,
	}

	unwrapped := omnistoreErr.Unwrap()
	if unwrapped != underlyingErr {
		t.Errorf("Unwrap() = %v, want %v", unwrapped, underlyingErr)
	}
}

func TestError_Wrapping(t *testing.T) {
	underlyingErr := ErrNotFound
	omnistoreErr := &Error{
		Op:     "Get",
		Bucket: "bucket",
		Key:    "key",
		Err:    underlyingErr,
	}

	// Test that errors.Is works with wrapped errors
	if !errors.Is(omnistoreErr, ErrNotFound) {
		t.Errorf("errors.Is should find ErrNotFound in wrapped error")
	}

	// Test that errors.Is works with the Error type itself
	if !errors.Is(omnistoreErr, omnistoreErr) {
		t.Errorf("errors.Is should match the error with itself")
	}

	// Test that errors.Is returns false for different sentinel errors
	if errors.Is(omnistoreErr, ErrAlreadyExists) {
		t.Errorf("errors.Is should not match different sentinel error")
	}
}

func TestAsErr(t *testing.T) {
	t.Run("direct Error type", func(t *testing.T) {
		originalErr := &Error{
			Op:     "Put",
			Bucket: "bucket",
			Key:    "key",
			Err:    ErrAlreadyExists,
		}

		result := AsErr(originalErr)
		if result != originalErr {
			t.Errorf("AsErr should return the same Error instance")
		}
	})

	t.Run("wrapped Error type", func(t *testing.T) {
		omnistoreErr := &Error{
			Op:     "Delete",
			Bucket: "bucket",
			Key:    "key",
			Err:    ErrNotFound,
		}
		wrappedErr := fmt.Errorf("operation failed: %w", omnistoreErr)

		result := AsErr(wrappedErr)
		if result != omnistoreErr {
			t.Errorf("AsErr should extract the wrapped Error")
		}
	})

	t.Run("non-Error type", func(t *testing.T) {
		regularErr := errors.New("regular error")

		result := AsErr(regularErr)
		if result != nil {
			t.Errorf("AsErr should return nil for non-Error types")
		}
	})

	t.Run("nil error", func(t *testing.T) {
		result := AsErr(nil)
		if result != nil {
			t.Errorf("AsErr should return nil for nil error")
		}
	})
}

func TestIs(t *testing.T) {
	t.Run("direct sentinel error", func(t *testing.T) {
		if !Is(ErrNotFound, ErrNotFound) {
			t.Errorf("Is should return true for same sentinel error")
		}
	})

	t.Run("wrapped in Error", func(t *testing.T) {
		omnistoreErr := &Error{
			Op:     "Get",
			Bucket: "bucket",
			Key:    "key",
			Err:    ErrNotFound,
		}

		if !Is(omnistoreErr, ErrNotFound) {
			t.Errorf("Is should find sentinel error in Error wrapper")
		}
	})

	t.Run("wrapped in fmt.Errorf", func(t *testing.T) {
		omnistoreErr := &Error{
			Op:     "Get",
			Bucket: "bucket",
			Key:    "key",
			Err:    ErrNotFound,
		}
		wrappedErr := fmt.Errorf("operation failed: %w", omnistoreErr)

		if !Is(wrappedErr, ErrNotFound) {
			t.Errorf("Is should find sentinel error through multiple layers of wrapping")
		}
	})

	t.Run("different sentinel errors", func(t *testing.T) {
		if Is(ErrNotFound, ErrAlreadyExists) {
			t.Errorf("Is should return false for different sentinel errors")
		}
	})
}

func TestError_TemporaryAndRetryAfter(t *testing.T) {
	retryAfter := 5 * time.Second
	err := &Error{
		Op:         "Put",
		Bucket:     "bucket",
		Key:        "key",
		Err:        ErrTransient,
		Temporary:  true,
		RetryAfter: retryAfter,
	}

	if !err.Temporary {
		t.Errorf("Temporary should be true")
	}

	if err.RetryAfter != retryAfter {
		t.Errorf("RetryAfter = %v, want %v", err.RetryAfter, retryAfter)
	}
}

func TestComplexErrorWrapping(t *testing.T) {
	// Create a chain of wrapped errors
	baseErr := errors.New("connection refused")
	wrappedErr := fmt.Errorf("network error: %w", baseErr)
	omnistoreErr := &Error{
		Op:     "Put",
		Bucket: "bucket",
		Key:    "key",
		Err:    wrappedErr,
	}
	finalErr := fmt.Errorf("upload failed: %w", omnistoreErr)

	// Test that AsErr can extract the Error from the chain
	result := AsErr(finalErr)
	if result != omnistoreErr {
		t.Errorf("AsErr should extract Error from complex wrapping chain")
	}

	// Test that errors.Is can find the base error through the chain
	if !errors.Is(finalErr, baseErr) {
		t.Errorf("errors.Is should find base error through complex wrapping chain")
	}

	// Test that our Is helper works the same way
	if !Is(finalErr, baseErr) {
		t.Errorf("Is should find base error through complex wrapping chain")
	}
}

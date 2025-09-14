package retry

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// FakeClock implements Clock for deterministic testing.
type FakeClock struct {
	currentTime time.Time
	sleepCalls  []time.Duration
}

// NewFakeClock creates a new FakeClock starting at the given time.
func NewFakeClock(startTime time.Time) *FakeClock {
	return &FakeClock{
		currentTime: startTime,
		sleepCalls:  make([]time.Duration, 0),
	}
}

// Now returns the current fake time.
func (f *FakeClock) Now() time.Time {
	return f.currentTime
}

// Sleep records the sleep duration and advances the fake time.
func (f *FakeClock) Sleep(d time.Duration) {
	f.sleepCalls = append(f.sleepCalls, d)
	f.currentTime = f.currentTime.Add(d)
}

// Advance advances the fake time by the given duration.
func (f *FakeClock) Advance(d time.Duration) {
	f.currentTime = f.currentTime.Add(d)
}

// SleepCalls returns the recorded sleep durations.
func (f *FakeClock) SleepCalls() []time.Duration {
	return f.sleepCalls
}

// Reset resets the sleep calls and sets the time to the given value.
func (f *FakeClock) Reset(t time.Time) {
	f.currentTime = t
	f.sleepCalls = f.sleepCalls[:0]
}

func TestDo_Success(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		return nil // Success on first try
	}

	opts := Options{
		MaxAttempts: 3,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if err != nil {
		t.Errorf("Expected success, got error: %v", err)
	}

	if callCount != 1 {
		t.Errorf("Expected 1 call, got %d", callCount)
	}

	if len(clock.SleepCalls()) != 0 {
		t.Errorf("Expected no sleep calls, got %v", clock.SleepCalls())
	}
}

func TestDo_RetryableError(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		if callCount < 3 {
			return omnistore.ErrTransient // Retryable error
		}
		return nil // Success on third try
	}

	opts := Options{
		MaxAttempts: 3,
		BaseDelay:   100 * time.Millisecond,
		Multiplier:  2.0,
		Jitter:      0, // No jitter for deterministic testing
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if err != nil {
		t.Errorf("Expected success, got error: %v", err)
	}

	if callCount != 3 {
		t.Errorf("Expected 3 calls, got %d", callCount)
	}

	sleepCalls := clock.SleepCalls()
	expectedSleeps := []time.Duration{
		100 * time.Millisecond, // First retry
		200 * time.Millisecond, // Second retry
	}

	if len(sleepCalls) != len(expectedSleeps) {
		t.Errorf("Expected %d sleep calls, got %d", len(expectedSleeps), len(sleepCalls))
	}

	for i, expected := range expectedSleeps {
		if i < len(sleepCalls) && sleepCalls[i] != expected {
			t.Errorf("Sleep call %d: expected %v, got %v", i, expected, sleepCalls[i])
		}
	}
}

func TestDo_NonRetryableError(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	expectedErr := errors.New("non-retryable error")
	op := func() error {
		callCount++
		return expectedErr
	}

	opts := Options{
		MaxAttempts: 3,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if err != expectedErr {
		t.Errorf("Expected %v, got %v", expectedErr, err)
	}

	if callCount != 1 {
		t.Errorf("Expected 1 call, got %d", callCount)
	}

	if len(clock.SleepCalls()) != 0 {
		t.Errorf("Expected no sleep calls, got %v", clock.SleepCalls())
	}
}

func TestDo_MaxAttemptsExceeded(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		return omnistore.ErrTransient // Always retryable
	}

	opts := Options{
		MaxAttempts: 2,
		BaseDelay:   50 * time.Millisecond,
		Multiplier:  2.0,
		Jitter:      0,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if !errors.Is(err, omnistore.ErrTransient) {
		t.Errorf("Expected ErrTransient, got %v", err)
	}

	if callCount != 2 {
		t.Errorf("Expected 2 calls, got %d", callCount)
	}

	sleepCalls := clock.SleepCalls()
	expectedSleeps := []time.Duration{
		50 * time.Millisecond, // Only one retry sleep
	}

	if len(sleepCalls) != len(expectedSleeps) {
		t.Errorf("Expected %d sleep calls, got %d", len(expectedSleeps), len(sleepCalls))
	}
}

func TestDo_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		if callCount == 2 {
			cancel() // Cancel after second attempt
		}
		return omnistore.ErrTransient
	}

	opts := Options{
		MaxAttempts: 5,
		BaseDelay:   100 * time.Millisecond,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)

	// Should return the last error, not context.Canceled
	if !errors.Is(err, omnistore.ErrTransient) {
		t.Errorf("Expected ErrTransient, got %v", err)
	}

	if callCount != 2 {
		t.Errorf("Expected 2 calls, got %d", callCount)
	}
}

func TestDo_ContextCancelledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		return nil
	}

	opts := Options{
		MaxAttempts: 3,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled, got %v", err)
	}

	if callCount != 0 {
		t.Errorf("Expected 0 calls, got %d", callCount)
	}
}

func TestDo_ExponentialBackoff(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		return omnistore.ErrTransient
	}

	opts := Options{
		MaxAttempts: 4,
		BaseDelay:   100 * time.Millisecond,
		Multiplier:  3.0,
		Jitter:      0,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if !errors.Is(err, omnistore.ErrTransient) {
		t.Errorf("Expected ErrTransient, got %v", err)
	}

	sleepCalls := clock.SleepCalls()
	expectedSleeps := []time.Duration{
		100 * time.Millisecond, // 100 * 3^0
		300 * time.Millisecond, // 100 * 3^1
		900 * time.Millisecond, // 100 * 3^2
	}

	if len(sleepCalls) != len(expectedSleeps) {
		t.Errorf("Expected %d sleep calls, got %d", len(expectedSleeps), len(sleepCalls))
	}

	for i, expected := range expectedSleeps {
		if i < len(sleepCalls) && sleepCalls[i] != expected {
			t.Errorf("Sleep call %d: expected %v, got %v", i, expected, sleepCalls[i])
		}
	}
}

func TestDo_MaxDelayCap(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		return omnistore.ErrTransient
	}

	opts := Options{
		MaxAttempts: 4,
		BaseDelay:   1 * time.Second,
		MaxDelay:    2 * time.Second,
		Multiplier:  10.0, // Would normally give very large delays
		Jitter:      0,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if !errors.Is(err, omnistore.ErrTransient) {
		t.Errorf("Expected ErrTransient, got %v", err)
	}

	sleepCalls := clock.SleepCalls()
	for i, sleep := range sleepCalls {
		if sleep > opts.MaxDelay {
			t.Errorf("Sleep call %d exceeded max delay: %v > %v", i, sleep, opts.MaxDelay)
		}
	}
}

func TestDo_TemporaryError(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		if callCount < 3 {
			return &omnistore.Error{
				Op:        "test",
				Err:       errors.New("temporary error"),
				Temporary: true,
			}
		}
		return nil
	}

	opts := Options{
		MaxAttempts: 3,
		BaseDelay:   50 * time.Millisecond,
		Jitter:      0,
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if err != nil {
		t.Errorf("Expected success, got error: %v", err)
	}

	if callCount != 3 {
		t.Errorf("Expected 3 calls, got %d", callCount)
	}

	if len(clock.SleepCalls()) != 2 {
		t.Errorf("Expected 2 sleep calls, got %d", len(clock.SleepCalls()))
	}
}

func TestDo_CustomRetryable(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	customErr := errors.New("custom retryable error")

	callCount := 0
	op := func() error {
		callCount++
		if callCount < 3 {
			return customErr
		}
		return nil
	}

	opts := Options{
		MaxAttempts: 3,
		BaseDelay:   50 * time.Millisecond,
		Jitter:      0,
		Clock:       clock,
		IsRetryable: func(err error) bool {
			return errors.Is(err, customErr)
		},
	}

	err := Do(ctx, op, opts)
	if err != nil {
		t.Errorf("Expected success, got error: %v", err)
	}

	if callCount != 3 {
		t.Errorf("Expected 3 calls, got %d", callCount)
	}
}

func TestOptions_Defaults(t *testing.T) {
	opts := Options{
		Jitter: -1, // Use sentinel value to trigger default
	}
	opts.setDefaults()

	if opts.MaxAttempts != 3 {
		t.Errorf("Expected MaxAttempts=3, got %d", opts.MaxAttempts)
	}
	if opts.BaseDelay != 100*time.Millisecond {
		t.Errorf("Expected BaseDelay=100ms, got %v", opts.BaseDelay)
	}
	if opts.MaxDelay != 30*time.Second {
		t.Errorf("Expected MaxDelay=30s, got %v", opts.MaxDelay)
	}
	if opts.Multiplier != 2.0 {
		t.Errorf("Expected Multiplier=2.0, got %f", opts.Multiplier)
	}
	if opts.Jitter != 0.1 {
		t.Errorf("Expected Jitter=0.1, got %f", opts.Jitter)
	}
	if opts.Clock == nil {
		t.Errorf("Expected Clock to be set")
	}
	if opts.IsRetryable == nil {
		t.Errorf("Expected IsRetryable to be set")
	}
}

func TestDo_JitterBehavior(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		return omnistore.ErrTransient
	}

	// Test with jitter disabled (set to 0)
	opts := Options{
		MaxAttempts: 3,
		BaseDelay:   100 * time.Millisecond,
		Multiplier:  2.0,
		Jitter:      0, // No jitter
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if !errors.Is(err, omnistore.ErrTransient) {
		t.Errorf("Expected ErrTransient, got %v", err)
	}

	sleepCalls := clock.SleepCalls()
	expectedSleeps := []time.Duration{
		100 * time.Millisecond,
		200 * time.Millisecond,
	}

	if len(sleepCalls) != len(expectedSleeps) {
		t.Errorf("Expected %d sleep calls, got %d", len(expectedSleeps), len(sleepCalls))
	}

	for i, expected := range expectedSleeps {
		if i < len(sleepCalls) && sleepCalls[i] != expected {
			t.Errorf("Sleep call %d: expected %v, got %v", i, expected, sleepCalls[i])
		}
	}
}

func TestDo_JitterEnabled(t *testing.T) {
	ctx := context.Background()
	clock := NewFakeClock(time.Now())

	callCount := 0
	op := func() error {
		callCount++
		return omnistore.ErrTransient
	}

	// Test with jitter enabled - we can't test exact values due to randomness
	// but we can verify that sleep calls were made
	opts := Options{
		MaxAttempts: 3,
		BaseDelay:   100 * time.Millisecond,
		Multiplier:  2.0,
		Jitter:      0.5, // 50% jitter
		Clock:       clock,
	}

	err := Do(ctx, op, opts)
	if !errors.Is(err, omnistore.ErrTransient) {
		t.Errorf("Expected ErrTransient, got %v", err)
	}

	if callCount != 3 {
		t.Errorf("Expected 3 calls, got %d", callCount)
	}

	sleepCalls := clock.SleepCalls()
	if len(sleepCalls) != 2 {
		t.Errorf("Expected 2 sleep calls, got %d", len(sleepCalls))
	}

	// With jitter, we just verify that delays are reasonable (within bounds)
	for i, sleep := range sleepCalls {
		if sleep < 0 {
			t.Errorf("Sleep call %d should not be negative: %v", i, sleep)
		}
		// With 50% jitter on exponential backoff, delays should be reasonable
		// but we can't predict exact values due to randomness
	}
}

func TestRealClock(t *testing.T) {
	clock := RealClock{}

	// Test Now() returns a reasonable time
	now := clock.Now()
	if now.IsZero() {
		t.Errorf("RealClock.Now() should return a non-zero time")
	}

	// Test Sleep() - we use a very short duration to avoid slowing down tests
	start := time.Now()
	clock.Sleep(1 * time.Millisecond)
	elapsed := time.Since(start)

	if elapsed < 1*time.Millisecond {
		t.Errorf("RealClock.Sleep() should sleep for at least the requested duration")
	}
}

func TestDefaultIsRetryable(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "ErrTransient",
			err:      omnistore.ErrTransient,
			expected: true,
		},
		{
			name: "temporary omnistore error",
			err: &omnistore.Error{
				Op:        "test",
				Err:       errors.New("temp error"),
				Temporary: true,
			},
			expected: true,
		},
		{
			name: "non-temporary omnistore error",
			err: &omnistore.Error{
				Op:        "test",
				Err:       errors.New("permanent error"),
				Temporary: false,
			},
			expected: false,
		},
		{
			name:     "context canceled",
			err:      context.Canceled,
			expected: false,
		},
		{
			name:     "context deadline exceeded",
			err:      context.DeadlineExceeded,
			expected: false,
		},
		{
			name:     "regular error",
			err:      errors.New("regular error"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := defaultIsRetryable(tt.err)
			if result != tt.expected {
				t.Errorf("defaultIsRetryable(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

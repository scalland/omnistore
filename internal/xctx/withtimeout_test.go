package xctx

import (
	"context"
	"errors"
	"io"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// slowFakeClient implements Client for testing timeout/cancellation behavior
type slowFakeClient struct {
	putDelay time.Duration
	getDelay time.Duration
	mu       sync.Mutex
	canceled bool
}

func (f *slowFakeClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *omnistore.PutOptions) (*omnistore.ObjectMeta, error) {
	// Simulate slow operation
	timer := time.NewTimer(f.putDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		f.mu.Lock()
		f.canceled = true
		f.mu.Unlock()
		return nil, &omnistore.Error{Op: "Put", Err: omnistore.ErrCanceled}
	case <-timer.C:
		return &omnistore.ObjectMeta{Size: 100, ETag: "test-etag"}, nil
	}
}

func (f *slowFakeClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *omnistore.ObjectMeta, error) {
	// Simulate slow operation
	timer := time.NewTimer(f.getDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		f.mu.Lock()
		f.canceled = true
		f.mu.Unlock()
		return nil, nil, &omnistore.Error{Op: "Get", Err: omnistore.ErrCanceled}
	case <-timer.C:
		return io.NopCloser(strings.NewReader("test data")), &omnistore.ObjectMeta{Size: 9, ETag: "test-etag"}, nil
	}
}

func (f *slowFakeClient) wasCanceled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.canceled
}

// Minimal implementations for other methods
func (f *slowFakeClient) Delete(ctx context.Context, bucket, key string) error {
	return nil
}

func (f *slowFakeClient) Stat(ctx context.Context, bucket, key string) (*omnistore.ObjectMeta, error) {
	return &omnistore.ObjectMeta{Size: 100, ETag: "test-etag"}, nil
}

func (f *slowFakeClient) List(ctx context.Context, bucket string, opts *omnistore.ListOptions) ([]*omnistore.ObjectMeta, error) {
	return []*omnistore.ObjectMeta{{Size: 100, ETag: "test-etag"}}, nil
}

func (f *slowFakeClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*omnistore.ObjectMeta, error) {
	return &omnistore.ObjectMeta{Size: 100, ETag: "test-etag"}, nil
}

func (f *slowFakeClient) MultipartUpload(ctx context.Context, bucket, key string, opts *omnistore.PutOptions) (string, error) {
	return "upload-id", nil
}

func (f *slowFakeClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	return "part-etag", nil
}

func (f *slowFakeClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*omnistore.ObjectMeta, error) {
	return &omnistore.ObjectMeta{Size: 100, ETag: "test-etag"}, nil
}

func (f *slowFakeClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	return nil
}

func (f *slowFakeClient) PresignGet(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return &url.URL{Scheme: "https", Host: "example.com"}, nil
}

func (f *slowFakeClient) PresignPut(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return &url.URL{Scheme: "https", Host: "example.com"}, nil
}

func TestWithSoftTimeout_Put_Success(t *testing.T) {
	fake := &slowFakeClient{putDelay: 50 * time.Millisecond}

	// Use a timeout longer than the operation delay
	ctx, cancel := WithSoftTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	meta, err := fake.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}
	if fake.wasCanceled() {
		t.Error("Operation should not have been canceled")
	}
}

func TestWithSoftTimeout_Put_Timeout(t *testing.T) {
	fake := &slowFakeClient{putDelay: 200 * time.Millisecond}

	// Use a timeout shorter than the operation delay
	ctx, cancel := WithSoftTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := fake.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}

	// Check that the error is wrapped as ErrCanceled
	if !errors.Is(err, omnistore.ErrCanceled) {
		t.Errorf("Expected error to be ErrCanceled, got %v", err)
	}

	// Check that the operation detected cancellation
	if !fake.wasCanceled() {
		t.Error("Operation should have detected cancellation")
	}

	// Check that it's wrapped as an omnistore.Error
	var omnistoreErr *omnistore.Error
	if !errors.As(err, &omnistoreErr) {
		t.Error("Expected error to be wrapped as omnistore.Error")
	} else {
		if omnistoreErr.Op != "Put" {
			t.Errorf("Expected Op to be 'Put', got %s", omnistoreErr.Op)
		}
	}
}

func TestWithSoftTimeout_Get_Success(t *testing.T) {
	fake := &slowFakeClient{getDelay: 50 * time.Millisecond}

	ctx, cancel := WithSoftTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	rc, meta, err := fake.Get(ctx, "test-bucket", "test-key")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if rc == nil {
		t.Fatal("Expected ReadCloser to be non-nil")
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}
	if fake.wasCanceled() {
		t.Error("Operation should not have been canceled")
	}

	rc.Close()
}

func TestWithSoftTimeout_Get_Timeout(t *testing.T) {
	fake := &slowFakeClient{getDelay: 200 * time.Millisecond}

	ctx, cancel := WithSoftTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	rc, meta, err := fake.Get(ctx, "test-bucket", "test-key")

	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}
	if rc != nil {
		t.Error("Expected ReadCloser to be nil on error")
		rc.Close()
	}
	if meta != nil {
		t.Error("Expected metadata to be nil on error")
	}

	// Check that the error is wrapped as ErrCanceled
	if !errors.Is(err, omnistore.ErrCanceled) {
		t.Errorf("Expected error to be ErrCanceled, got %v", err)
	}

	// Check that the operation detected cancellation
	if !fake.wasCanceled() {
		t.Error("Operation should have detected cancellation")
	}

	// Check that it's wrapped as an omnistore.Error
	var omnistoreErr *omnistore.Error
	if !errors.As(err, &omnistoreErr) {
		t.Error("Expected error to be wrapped as omnistore.Error")
	} else {
		if omnistoreErr.Op != "Get" {
			t.Errorf("Expected Op to be 'Get', got %s", omnistoreErr.Op)
		}
	}
}

func TestWithSoftTimeout_ManualCancel(t *testing.T) {
	fake := &slowFakeClient{putDelay: 200 * time.Millisecond}

	ctx, cancel := WithSoftTimeout(context.Background(), 1*time.Second) // Long timeout

	// Cancel manually after a short delay
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	_, err := fake.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err == nil {
		t.Fatal("Expected cancellation error, got nil")
	}

	// Should still convert to ErrCanceled
	if !errors.Is(err, omnistore.ErrCanceled) {
		t.Errorf("Expected error to be ErrCanceled, got %v", err)
	}

	if !fake.wasCanceled() {
		t.Error("Operation should have detected cancellation")
	}
}

func TestConvertContextError_DeadlineExceeded(t *testing.T) {
	err := ConvertContextError(context.DeadlineExceeded, "TestOp")

	var omnistoreErr *omnistore.Error
	if !errors.As(err, &omnistoreErr) {
		t.Fatal("Expected omnistore.Error")
	}

	if omnistoreErr.Op != "TestOp" {
		t.Errorf("Expected Op 'TestOp', got %s", omnistoreErr.Op)
	}

	if !errors.Is(err, omnistore.ErrCanceled) {
		t.Error("Expected underlying error to be ErrCanceled")
	}
}

func TestConvertContextError_Canceled(t *testing.T) {
	err := ConvertContextError(context.Canceled, "TestOp")

	var omnistoreErr *omnistore.Error
	if !errors.As(err, &omnistoreErr) {
		t.Fatal("Expected omnistore.Error")
	}

	if omnistoreErr.Op != "TestOp" {
		t.Errorf("Expected Op 'TestOp', got %s", omnistoreErr.Op)
	}

	if !errors.Is(err, omnistore.ErrCanceled) {
		t.Error("Expected underlying error to be ErrCanceled")
	}
}

func TestConvertContextError_NilError(t *testing.T) {
	err := ConvertContextError(nil, "TestOp")
	if err != nil {
		t.Errorf("Expected nil, got %v", err)
	}
}

func TestConvertContextError_OtherError(t *testing.T) {
	originalErr := errors.New("some other error")
	err := ConvertContextError(originalErr, "TestOp")

	if err != originalErr {
		t.Errorf("Expected original error to be returned unchanged, got %v", err)
	}
}

func TestSoftTimeoutContext_Err_DeadlineExceeded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
	defer cancel()

	// Wait for timeout
	time.Sleep(10 * time.Millisecond)

	softCtx := &softTimeoutContext{Context: ctx}
	err := softCtx.Err()

	var omnistoreErr *omnistore.Error
	if !errors.As(err, &omnistoreErr) {
		t.Fatalf("Expected omnistore.Error, got %T: %v", err, err)
	}

	if omnistoreErr.Op != "timeout" {
		t.Errorf("Expected Op 'timeout', got %s", omnistoreErr.Op)
	}

	if !errors.Is(err, omnistore.ErrCanceled) {
		t.Error("Expected underlying error to be ErrCanceled")
	}
}

func TestSoftTimeoutContext_Err_Canceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	softCtx := &softTimeoutContext{Context: ctx}
	err := softCtx.Err()

	var omnistoreErr *omnistore.Error
	if !errors.As(err, &omnistoreErr) {
		t.Fatalf("Expected omnistore.Error, got %T: %v", err, err)
	}

	if omnistoreErr.Op != "canceled" {
		t.Errorf("Expected Op 'canceled', got %s", omnistoreErr.Op)
	}

	if !errors.Is(err, omnistore.ErrCanceled) {
		t.Error("Expected underlying error to be ErrCanceled")
	}
}

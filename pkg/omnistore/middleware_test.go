package omnistore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"
)

// middlewareFakeClient implements Client for testing purposes
type middlewareFakeClient struct {
	putFunc                 func(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error)
	getFunc                 func(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error)
	deleteFunc              func(ctx context.Context, bucket, key string) error
	statFunc                func(ctx context.Context, bucket, key string) (*ObjectMeta, error)
	listFunc                func(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error)
	copyFunc                func(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error)
	multipartUploadFunc     func(ctx context.Context, bucket, key string, opts *PutOptions) (string, error)
	multipartUploadPartFunc func(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error)
	multipartCompleteFunc   func(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error)
	multipartAbortFunc      func(ctx context.Context, bucket, key, uploadID string) error
	presignGetFunc          func(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error)
	presignPutFunc          func(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error)
}

func (f *middlewareFakeClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	if f.putFunc != nil {
		return f.putFunc(ctx, bucket, key, data, opts)
	}
	return &ObjectMeta{Size: 1024, ETag: "test-etag"}, nil
}

func (f *middlewareFakeClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	if f.getFunc != nil {
		return f.getFunc(ctx, bucket, key)
	}
	return io.NopCloser(strings.NewReader("test data")), &ObjectMeta{Size: 9, ETag: "test-etag"}, nil
}

func (f *middlewareFakeClient) Delete(ctx context.Context, bucket, key string) error {
	if f.deleteFunc != nil {
		return f.deleteFunc(ctx, bucket, key)
	}
	return nil
}

func (f *middlewareFakeClient) Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error) {
	if f.statFunc != nil {
		return f.statFunc(ctx, bucket, key)
	}
	return &ObjectMeta{Size: 1024, ETag: "test-etag"}, nil
}

func (f *middlewareFakeClient) List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error) {
	if f.listFunc != nil {
		return f.listFunc(ctx, bucket, opts)
	}
	return &ListPage{
		Objects: []*ObjectMeta{
			{Size: 100, ETag: "etag1"},
			{Size: 200, ETag: "etag2"},
		},
	}, nil
}

func (f *middlewareFakeClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	if f.copyFunc != nil {
		return f.copyFunc(ctx, srcBucket, srcKey, dstBucket, dstKey)
	}
	return &ObjectMeta{Size: 512, ETag: "copy-etag"}, nil
}

func (f *middlewareFakeClient) MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error) {
	if f.multipartUploadFunc != nil {
		return f.multipartUploadFunc(ctx, bucket, key, opts)
	}
	return "upload-id-123", nil
}

func (f *middlewareFakeClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	if f.multipartUploadPartFunc != nil {
		return f.multipartUploadPartFunc(ctx, bucket, key, uploadID, partNumber, data)
	}
	return "part-etag-123", nil
}

func (f *middlewareFakeClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error) {
	if f.multipartCompleteFunc != nil {
		return f.multipartCompleteFunc(ctx, bucket, key, uploadID, parts)
	}
	return &ObjectMeta{Size: 2048, ETag: "multipart-etag"}, nil
}

func (f *middlewareFakeClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	if f.multipartAbortFunc != nil {
		return f.multipartAbortFunc(ctx, bucket, key, uploadID)
	}
	return nil
}

func (f *middlewareFakeClient) PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	if f.presignGetFunc != nil {
		return f.presignGetFunc(ctx, bucket, key, opts)
	}
	return &url.URL{Scheme: "https", Host: "example.com", Path: "/get"}, nil
}

func (f *middlewareFakeClient) PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	if f.presignPutFunc != nil {
		return f.presignPutFunc(ctx, bucket, key, opts)
	}
	return &url.URL{Scheme: "https", Host: "example.com", Path: "/put"}, nil
}

func (f *middlewareFakeClient) Caps() Capabilities {
	return Capabilities{
		Presign:        true,
		Multipart:      true,
		ServerSideCopy: true,
		Metadata:       true,
	}
}

// testLogger captures log messages for testing
type testLogger struct {
	messages []string
}

func (t *testLogger) Debugf(format string, args ...interface{}) {
	t.messages = append(t.messages, fmt.Sprintf("DEBUG: "+format, args...))
}

func (t *testLogger) Infof(format string, args ...interface{}) {
	t.messages = append(t.messages, fmt.Sprintf("INFO: "+format, args...))
}

func (t *testLogger) Warnf(format string, args ...interface{}) {
	t.messages = append(t.messages, fmt.Sprintf("WARN: "+format, args...))
}

func (t *testLogger) Errorf(format string, args ...interface{}) {
	t.messages = append(t.messages, fmt.Sprintf("ERROR: "+format, args...))
}

// testMetricsProvider captures metrics for testing
type testMetricsProvider struct {
	counters map[string]int64
	timers   map[string]time.Duration
	gauges   map[string]float64
	allTags  []map[string]string // Store all tags to track multiple operations
}

func newTestMetricsProvider() *testMetricsProvider {
	return &testMetricsProvider{
		counters: make(map[string]int64),
		timers:   make(map[string]time.Duration),
		gauges:   make(map[string]float64),
		allTags:  make([]map[string]string, 0),
	}
}

func (t *testMetricsProvider) Counter(name string, value int64, tags map[string]string) {
	t.counters[name] += value
	t.allTags = append(t.allTags, tags)
}

func (t *testMetricsProvider) Timer(name string, duration time.Duration, tags map[string]string) {
	t.timers[name] = duration
	// Don't store timer tags separately since counter already captures them
}

func (t *testMetricsProvider) Gauge(name string, value float64, tags map[string]string) {
	t.gauges[name] = value
	// Don't store gauge tags separately since counter already captures them
}

func TestWithLogging_Put_Success(t *testing.T) {
	logger := &testLogger{}
	fake := &middlewareFakeClient{}

	client := WithLogging(logger)(fake)

	ctx := context.Background()
	meta, err := client.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	if len(logger.messages) != 1 {
		t.Fatalf("Expected 1 log message, got %d", len(logger.messages))
	}

	msg := logger.messages[0]
	if !strings.Contains(msg, "INFO: omnistore.Put") {
		t.Errorf("Expected INFO Put message, got: %s", msg)
	}
	if !strings.Contains(msg, "bucket=test-bucket") {
		t.Errorf("Expected bucket in log message, got: %s", msg)
	}
	if !strings.Contains(msg, "key=test-key") {
		t.Errorf("Expected key in log message, got: %s", msg)
	}
	if !strings.Contains(msg, "size=1024") {
		t.Errorf("Expected size in log message, got: %s", msg)
	}
}

func TestWithLogging_Put_Error(t *testing.T) {
	logger := &testLogger{}
	fake := &middlewareFakeClient{
		putFunc: func(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
			return nil, errors.New("put failed")
		},
	}

	client := WithLogging(logger)(fake)

	ctx := context.Background()
	_, err := client.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if len(logger.messages) != 1 {
		t.Fatalf("Expected 1 log message, got %d", len(logger.messages))
	}

	msg := logger.messages[0]
	if !strings.Contains(msg, "ERROR: omnistore.Put") {
		t.Errorf("Expected ERROR Put message, got: %s", msg)
	}
	if !strings.Contains(msg, "error=put failed") {
		t.Errorf("Expected error in log message, got: %s", msg)
	}
}

func TestWithLogging_Get(t *testing.T) {
	logger := &testLogger{}
	fake := &middlewareFakeClient{}

	client := WithLogging(logger)(fake)

	ctx := context.Background()
	rc, meta, err := client.Get(ctx, "test-bucket", "test-key")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if rc == nil {
		t.Fatal("Expected ReadCloser to be non-nil")
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	rc.Close()

	if len(logger.messages) != 1 {
		t.Fatalf("Expected 1 log message, got %d", len(logger.messages))
	}

	msg := logger.messages[0]
	if !strings.Contains(msg, "INFO: omnistore.Get") {
		t.Errorf("Expected INFO Get message, got: %s", msg)
	}
	if !strings.Contains(msg, "size=9") {
		t.Errorf("Expected size in log message, got: %s", msg)
	}
}

func TestWithLogging_List(t *testing.T) {
	logger := &testLogger{}
	fake := &middlewareFakeClient{}

	client := WithLogging(logger)(fake)

	ctx := context.Background()
	objects, err := client.List(ctx, "test-bucket", nil)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(objects.Objects) != 2 {
		t.Fatalf("Expected 2 objects, got %d", len(objects.Objects))
	}

	if len(logger.messages) != 1 {
		t.Fatalf("Expected 1 log message, got %d", len(logger.messages))
	}

	msg := logger.messages[0]
	if !strings.Contains(msg, "INFO: omnistore.List") {
		t.Errorf("Expected INFO List message, got: %s", msg)
	}
	if !strings.Contains(msg, "size=2") {
		t.Errorf("Expected count in log message, got: %s", msg)
	}
}

func TestWithLogging_Copy(t *testing.T) {
	logger := &testLogger{}
	fake := &middlewareFakeClient{}

	client := WithLogging(logger)(fake)

	ctx := context.Background()
	meta, err := client.Copy(ctx, "src-bucket", "src-key", "dst-bucket", "dst-key")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	if len(logger.messages) != 1 {
		t.Fatalf("Expected 1 log message, got %d", len(logger.messages))
	}

	msg := logger.messages[0]
	if !strings.Contains(msg, "INFO: omnistore.Copy") {
		t.Errorf("Expected INFO Copy message, got: %s", msg)
	}
	if !strings.Contains(msg, "bucket=src-bucket/src-key->dst-bucket/dst-key") {
		t.Errorf("Expected copy path in log message, got: %s", msg)
	}
}

func TestWithMetrics_Put_Success(t *testing.T) {
	provider := newTestMetricsProvider()
	fake := &middlewareFakeClient{}

	client := WithMetrics(provider)(fake)

	ctx := context.Background()
	meta, err := client.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	// Check counter
	if count := provider.counters["omnistore.operation.count"]; count != 1 {
		t.Errorf("Expected counter to be 1, got %d", count)
	}

	// Check timer
	if _, exists := provider.timers["omnistore.operation.duration"]; !exists {
		t.Error("Expected timer to be recorded")
	}

	// Check gauge
	if size := provider.gauges["omnistore.object.size"]; size != 1024 {
		t.Errorf("Expected size gauge to be 1024, got %f", size)
	}

	// Check tags
	if len(provider.allTags) == 0 {
		t.Fatal("Expected tags to be recorded")
	}
	tags := provider.allTags[len(provider.allTags)-1] // Get the last recorded tags
	if tags["operation"] != "put" {
		t.Errorf("Expected operation tag to be 'put', got %s", tags["operation"])
	}
	if tags["bucket"] != "test-bucket" {
		t.Errorf("Expected bucket tag to be 'test-bucket', got %s", tags["bucket"])
	}
	if _, hasError := tags["error"]; hasError {
		t.Error("Expected no error tag for success case")
	}
}

func TestWithMetrics_Put_Error(t *testing.T) {
	provider := newTestMetricsProvider()
	fake := &middlewareFakeClient{
		putFunc: func(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
			return nil, errors.New("put failed")
		},
	}

	client := WithMetrics(provider)(fake)

	ctx := context.Background()
	_, err := client.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	// Check counter
	if count := provider.counters["omnistore.operation.count"]; count != 1 {
		t.Errorf("Expected counter to be 1, got %d", count)
	}

	// Check error tag
	if len(provider.allTags) == 0 {
		t.Fatal("Expected tags to be recorded")
	}
	tags := provider.allTags[len(provider.allTags)-1]
	if tags["error"] != "true" {
		t.Errorf("Expected error tag to be 'true', got %s", tags["error"])
	}
}

func TestWithMetrics_List(t *testing.T) {
	provider := newTestMetricsProvider()
	fake := &middlewareFakeClient{}

	client := WithMetrics(provider)(fake)

	ctx := context.Background()
	objects, err := client.List(ctx, "test-bucket", nil)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(objects.Objects) != 2 {
		t.Fatalf("Expected 2 objects, got %d", len(objects.Objects))
	}

	// Check list count gauge
	if count := provider.gauges["omnistore.list.count"]; count != 2 {
		t.Errorf("Expected list count gauge to be 2, got %f", count)
	}
}

func TestWithMetrics_Copy(t *testing.T) {
	provider := newTestMetricsProvider()
	fake := &middlewareFakeClient{}

	client := WithMetrics(provider)(fake)

	ctx := context.Background()
	meta, err := client.Copy(ctx, "src-bucket", "src-key", "dst-bucket", "dst-key")

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	// Check tags for copy operation
	if len(provider.allTags) == 0 {
		t.Fatal("Expected tags to be recorded")
	}
	tags := provider.allTags[len(provider.allTags)-1]
	if tags["operation"] != "copy" {
		t.Errorf("Expected operation tag to be 'copy', got %s", tags["operation"])
	}
	if tags["src_bucket"] != "src-bucket" {
		t.Errorf("Expected src_bucket tag to be 'src-bucket', got %s", tags["src_bucket"])
	}
	if tags["dst_bucket"] != "dst-bucket" {
		t.Errorf("Expected dst_bucket tag to be 'dst-bucket', got %s", tags["dst_bucket"])
	}
}

func TestWithMetrics_MultipartOperations(t *testing.T) {
	provider := newTestMetricsProvider()
	fake := &middlewareFakeClient{}

	client := WithMetrics(provider)(fake)

	ctx := context.Background()

	// Test multipart upload
	uploadID, err := client.MultipartUpload(ctx, "test-bucket", "test-key", nil)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if uploadID != "upload-id-123" {
		t.Errorf("Expected upload ID 'upload-id-123', got %s", uploadID)
	}

	// Test multipart upload part
	etag, err := client.MultipartUploadPart(ctx, "test-bucket", "test-key", uploadID, 1, strings.NewReader("part data"))
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if etag != "part-etag-123" {
		t.Errorf("Expected etag 'part-etag-123', got %s", etag)
	}

	// Test multipart complete
	meta, err := client.MultipartComplete(ctx, "test-bucket", "test-key", uploadID, []string{etag})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	// Check that all operations were recorded
	expectedOps := []string{"multipart_upload", "multipart_upload_part", "multipart_complete"}
	for _, expectedOp := range expectedOps {
		found := false
		for _, tags := range provider.allTags {
			if tags["operation"] == expectedOp {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected to find operation %s in metrics", expectedOp)
		}
	}
}

func TestMiddleware_Chaining(t *testing.T) {
	logger := &testLogger{}
	provider := newTestMetricsProvider()
	fake := &middlewareFakeClient{}

	// Chain both middleware
	client := WithMetrics(provider)(WithLogging(logger)(fake))

	ctx := context.Background()
	_, err := client.Put(ctx, "test-bucket", "test-key", strings.NewReader("data"), nil)

	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Check that both middleware recorded the operation
	if len(logger.messages) != 1 {
		t.Errorf("Expected 1 log message, got %d", len(logger.messages))
	}

	if count := provider.counters["omnistore.operation.count"]; count != 1 {
		t.Errorf("Expected counter to be 1, got %d", count)
	}
}

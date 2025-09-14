package multipartmgr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// mockPartUploader implements PartUploader for testing
type mockPartUploader struct {
	mu              sync.Mutex
	uploads         map[string][]Part
	uploadID        string
	failPart        int  // Which part number to fail (0 = none)
	failInitiate    bool // Whether to fail initiation
	failComplete    bool // Whether to fail completion
	simulateLatency time.Duration
}

func newMockPartUploader() *mockPartUploader {
	return &mockPartUploader{
		uploads:  make(map[string][]Part),
		uploadID: "test-upload-id",
	}
}

func (m *mockPartUploader) InitiateMultipartUpload(ctx context.Context, bucket, key string) (string, error) {
	if m.failInitiate {
		return "", errors.New("mock initiate failure")
	}

	if m.simulateLatency > 0 {
		time.Sleep(m.simulateLatency)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	uploadKey := fmt.Sprintf("%s/%s", bucket, key)
	m.uploads[uploadKey] = nil
	return m.uploadID, nil
}

func (m *mockPartUploader) UploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data []byte) (string, error) {
	if m.failPart == partNumber {
		return "", fmt.Errorf("mock failure for part %d", partNumber)
	}

	if m.simulateLatency > 0 {
		time.Sleep(m.simulateLatency)
	}

	etag := fmt.Sprintf("etag-%d", partNumber)
	return etag, nil
}

func (m *mockPartUploader) CompleteMultipartUpload(ctx context.Context, bucket, key, uploadID string, parts []Part) error {
	if m.failComplete {
		return errors.New("mock complete failure")
	}

	if m.simulateLatency > 0 {
		time.Sleep(m.simulateLatency)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	uploadKey := fmt.Sprintf("%s/%s", bucket, key)
	m.uploads[uploadKey] = parts
	return nil
}

func (m *mockPartUploader) AbortMultipartUpload(ctx context.Context, bucket, key, uploadID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	uploadKey := fmt.Sprintf("%s/%s", bucket, key)
	delete(m.uploads, uploadKey)
	return nil
}

func (m *mockPartUploader) getUploadedParts(bucket, key string) []Part {
	m.mu.Lock()
	defer m.mu.Unlock()

	uploadKey := fmt.Sprintf("%s/%s", bucket, key)
	return m.uploads[uploadKey]
}

func TestManagerNew(t *testing.T) {
	// Test with nil config (should use defaults)
	mgr := New(nil)
	if mgr.config.PartSize != 5*1024*1024 {
		t.Errorf("Expected default part size 5MB, got %d", mgr.config.PartSize)
	}
	if mgr.config.Concurrency != 4 {
		t.Errorf("Expected default concurrency 4, got %d", mgr.config.Concurrency)
	}

	// Test with custom config
	config := &Config{
		PartSize:    10 * 1024 * 1024,
		Concurrency: 8,
		RetryCount:  5,
	}
	mgr = New(config)
	if mgr.config.PartSize != config.PartSize {
		t.Errorf("Expected part size %d, got %d", config.PartSize, mgr.config.PartSize)
	}
}

func TestSplitIntoParts(t *testing.T) {
	mgr := New(&Config{PartSize: 10}) // 10 bytes per part

	data := []byte("hello world test data")
	parts := mgr.splitIntoParts(data)

	expectedParts := 3 // 21 bytes / 10 = 3 parts
	if len(parts) != expectedParts {
		t.Errorf("Expected %d parts, got %d", expectedParts, len(parts))
	}

	// Verify part contents
	if string(parts[0].Data) != "hello worl" {
		t.Errorf("Part 1 content incorrect: %s", string(parts[0].Data))
	}
	if string(parts[1].Data) != "d test dat" {
		t.Errorf("Part 2 content incorrect: %s", string(parts[1].Data))
	}
	if string(parts[2].Data) != "a" {
		t.Errorf("Part 3 content incorrect: %s", string(parts[2].Data))
	}

	// Verify part numbers
	for i, part := range parts {
		if part.Number != i+1 {
			t.Errorf("Part %d has wrong number: %d", i, part.Number)
		}
	}
}

func TestUploadSuccess(t *testing.T) {
	mgr := New(&Config{
		PartSize:    5, // Small parts for testing
		Concurrency: 2,
		RetryCount:  1,
	})

	uploader := newMockPartUploader()
	data := strings.NewReader("hello world test")

	err := mgr.Upload(context.Background(), uploader, "test-bucket", "test-key", data)
	if err != nil {
		t.Fatalf("Upload failed: %v", err)
	}

	// Verify parts were uploaded
	parts := uploader.getUploadedParts("test-bucket", "test-key")
	if len(parts) == 0 {
		t.Fatal("No parts were uploaded")
	}

	// Verify all parts have ETags
	for i, part := range parts {
		if part.ETag == "" {
			t.Errorf("Part %d missing ETag", i+1)
		}
		if !part.Uploaded {
			t.Errorf("Part %d not marked as uploaded", i+1)
		}
	}
}

func TestUploadWithProgress(t *testing.T) {
	var totalTransferred, totalSize int64
	var progressCalls int

	mgr := New(&Config{
		PartSize:    5,
		Concurrency: 1,
		RetryCount:  1,
		Progress: func(transferred, total int64) {
			progressCalls++
			totalTransferred = transferred
			totalSize = total
		},
	})

	uploader := newMockPartUploader()
	testData := "hello world test data"
	data := strings.NewReader(testData)

	err := mgr.Upload(context.Background(), uploader, "test-bucket", "test-key", data)
	if err != nil {
		t.Fatalf("Upload failed: %v", err)
	}

	if progressCalls == 0 {
		t.Error("Progress callback was not called")
	}

	if totalSize != int64(len(testData)) {
		t.Errorf("Expected total size %d, got %d", len(testData), totalSize)
	}

	if totalTransferred != int64(len(testData)) {
		t.Errorf("Expected total transferred %d, got %d", len(testData), totalTransferred)
	}
}

func TestUploadFailureInitiate(t *testing.T) {
	mgr := New(&Config{PartSize: 5})
	uploader := newMockPartUploader()
	uploader.failInitiate = true

	data := strings.NewReader("hello world test")
	err := mgr.Upload(context.Background(), uploader, "test-bucket", "test-key", data)

	if err == nil {
		t.Fatal("Expected upload to fail on initiate")
	}
	if !strings.Contains(err.Error(), "initiate") {
		t.Errorf("Error should mention initiate failure: %v", err)
	}
}

func TestUploadFailureComplete(t *testing.T) {
	mgr := New(&Config{PartSize: 5})
	uploader := newMockPartUploader()
	uploader.failComplete = true

	data := strings.NewReader("hello world test")
	err := mgr.Upload(context.Background(), uploader, "test-bucket", "test-key", data)

	if err == nil {
		t.Fatal("Expected upload to fail on complete")
	}
	if !strings.Contains(err.Error(), "complete") {
		t.Errorf("Error should mention complete failure: %v", err)
	}
}

func TestUploadRetry(t *testing.T) {
	mgr := New(&Config{
		PartSize:   5,
		RetryCount: 2,
		RetryDelay: 1 * time.Millisecond, // Fast retries for testing
	})

	uploader := newMockPartUploader()
	uploader.failPart = 1 // Fail the first part

	data := strings.NewReader("hello world test")
	err := mgr.Upload(context.Background(), uploader, "test-bucket", "test-key", data)

	// Should fail after retries are exhausted
	if err == nil {
		t.Fatal("Expected upload to fail after retries")
	}
	if !strings.Contains(err.Error(), "failed after") {
		t.Errorf("Error should mention retry failure: %v", err)
	}
}

func TestUploadSmallData(t *testing.T) {
	mgr := New(&Config{PartSize: 10})
	uploader := newMockPartUploader()

	data := strings.NewReader("small") // Smaller than part size
	err := mgr.Upload(context.Background(), uploader, "test-bucket", "test-key", data)

	if err == nil {
		t.Fatal("Expected upload to fail for small data")
	}
	if !strings.Contains(err.Error(), "too small") {
		t.Errorf("Error should mention data too small: %v", err)
	}
}

func TestEstimatePartCount(t *testing.T) {
	mgr := New(&Config{PartSize: 10})

	tests := []struct {
		size     int64
		expected int
	}{
		{5, 1},    // Smaller than part size
		{10, 1},   // Exactly part size
		{15, 2},   // 1.5 parts
		{25, 3},   // 2.5 parts
		{100, 10}, // Exactly 10 parts
	}

	for _, test := range tests {
		result := mgr.EstimatePartCount(test.size)
		if result != test.expected {
			t.Errorf("EstimatePartCount(%d) = %d, expected %d", test.size, result, test.expected)
		}
	}
}

func TestMinSizeForMultipart(t *testing.T) {
	mgr := New(&Config{PartSize: 100})
	minSize := mgr.MinSizeForMultipart()

	if minSize != 101 {
		t.Errorf("Expected min size 101, got %d", minSize)
	}
}

func TestConcurrentUpload(t *testing.T) {
	mgr := New(&Config{
		PartSize:    3, // Very small parts to ensure multiple parts
		Concurrency: 3,
		RetryCount:  1,
	})

	uploader := newMockPartUploader()
	uploader.simulateLatency = 10 * time.Millisecond // Simulate some latency

	data := strings.NewReader("hello world test data more data")

	start := time.Now()
	err := mgr.Upload(context.Background(), uploader, "test-bucket", "test-key", data)
	duration := time.Since(start)

	if err != nil {
		t.Fatalf("Upload failed: %v", err)
	}

	// With concurrency, this should take less time than sequential
	// This is a rough test - in practice the improvement would be more significant
	maxExpectedDuration := 200 * time.Millisecond
	if duration > maxExpectedDuration {
		t.Errorf("Upload took too long: %v (expected < %v)", duration, maxExpectedDuration)
	}

	// Verify parts were uploaded correctly
	parts := uploader.getUploadedParts("test-bucket", "test-key")
	if len(parts) == 0 {
		t.Fatal("No parts were uploaded")
	}
}

func BenchmarkMultipartUpload(b *testing.B) {
	mgr := New(&Config{
		PartSize:    1024, // 1KB parts
		Concurrency: 4,
		RetryCount:  1,
	})

	// Create test data (10KB)
	testData := strings.Repeat("a", 10*1024)

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		uploader := newMockPartUploader()
		data := strings.NewReader(testData)

		err := mgr.Upload(context.Background(), uploader, "bench-bucket", "bench-key", data)
		if err != nil {
			b.Fatalf("Upload failed: %v", err)
		}
	}
}

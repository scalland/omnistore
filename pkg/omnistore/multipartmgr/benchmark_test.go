package multipartmgr

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// sequentialUploader simulates a simple sequential uploader for comparison
type sequentialUploader struct {
	latencyPerMB time.Duration
}

func (s *sequentialUploader) upload(data io.Reader) error {
	// Simulate reading all data and uploading sequentially
	allData, err := io.ReadAll(data)
	if err != nil {
		return err
	}

	// Simulate upload time based on size
	sizeInMB := float64(len(allData)) / (1024 * 1024)
	uploadTime := time.Duration(sizeInMB * float64(s.latencyPerMB))
	time.Sleep(uploadTime)

	return nil
}

// mockMultipartUploader with simulated latency for benchmarking
type mockMultipartUploader struct {
	latencyPerPart time.Duration
}

func (m *mockMultipartUploader) InitiateMultipartUpload(ctx context.Context, bucket, key string) (string, error) {
	return "benchmark-upload-id", nil
}

func (m *mockMultipartUploader) UploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data []byte) (string, error) {
	// Simulate network latency per part
	time.Sleep(m.latencyPerPart)
	return fmt.Sprintf("etag-%d", partNumber), nil
}

func (m *mockMultipartUploader) CompleteMultipartUpload(ctx context.Context, bucket, key, uploadID string, parts []Part) error {
	return nil
}

func (m *mockMultipartUploader) AbortMultipartUpload(ctx context.Context, bucket, key, uploadID string) error {
	return nil
}

// BenchmarkSequentialVsMultipart compares single stream vs multipart throughput
func BenchmarkSequentialVsMultipart(b *testing.B) {
	// Test data: Large enough for multipart (over 5MB)
	testData := strings.Repeat("benchmark test data content that simulates a real file upload scenario with enough content to exceed the minimum part size threshold for multipart uploads", 1024*100) // ~10MB

	b.Run("Sequential", func(b *testing.B) {
		sequential := &sequentialUploader{
			latencyPerMB: 100 * time.Millisecond, // 100ms per MB
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			data := strings.NewReader(testData)
			err := sequential.upload(data)
			if err != nil {
				b.Fatalf("Sequential upload failed: %v", err)
			}
		}
	})

	b.Run("MultipartConcurrent", func(b *testing.B) {
		mgr := New(&Config{
			PartSize:    5 * 1024 * 1024, // 5MB parts
			Concurrency: 4,               // 4 concurrent uploads
			RetryCount:  1,
		})

		uploader := &mockMultipartUploader{
			latencyPerPart: 100 * time.Millisecond, // Same latency as sequential per part
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			data := strings.NewReader(testData)
			err := mgr.Upload(context.Background(), uploader, "bench", "key", data)
			if err != nil {
				b.Fatalf("Multipart upload failed: %v", err)
			}
		}
	})

	b.Run("MultipartHighConcurrency", func(b *testing.B) {
		mgr := New(&Config{
			PartSize:    1 * 1024 * 1024, // 1MB parts (more granular)
			Concurrency: 10,              // Higher concurrency
			RetryCount:  1,
		})

		uploader := &mockMultipartUploader{
			latencyPerPart: 50 * time.Millisecond, // Slightly less latency per smaller part
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			data := strings.NewReader(testData)
			err := mgr.Upload(context.Background(), uploader, "bench", "key", data)
			if err != nil {
				b.Fatalf("High concurrency upload failed: %v", err)
			}
		}
	})
}

// BenchmarkPartSizeImpact shows how part size affects performance
func BenchmarkPartSizeImpact(b *testing.B) {
	testData := strings.Repeat("data", 1024*25) // ~100KB test data

	partSizes := []int64{
		1 * 1024,        // 1KB
		10 * 1024,       // 10KB
		100 * 1024,      // 100KB
		1024 * 1024,     // 1MB
		5 * 1024 * 1024, // 5MB
	}

	for _, partSize := range partSizes {
		b.Run(fmt.Sprintf("PartSize%dKB", partSize/1024), func(b *testing.B) {
			mgr := New(&Config{
				PartSize:    partSize,
				Concurrency: 2,
				RetryCount:  1,
			})

			uploader := &mockMultipartUploader{
				latencyPerPart: 10 * time.Millisecond,
			}

			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				data := strings.NewReader(testData)
				err := mgr.Upload(context.Background(), uploader, "bench", "key", data)
				if err != nil {
					b.Fatalf("Upload failed: %v", err)
				}
			}
		})
	}
}

// BenchmarkConcurrencyImpact shows how concurrency affects performance
func BenchmarkConcurrencyImpact(b *testing.B) {
	testData := strings.Repeat("benchmark data for concurrency testing ", 1024*10) // ~400KB

	concurrencyLevels := []int{1, 2, 4, 8, 16}

	for _, concurrency := range concurrencyLevels {
		b.Run(fmt.Sprintf("Concurrency%d", concurrency), func(b *testing.B) {
			mgr := New(&Config{
				PartSize:    50 * 1024, // 50KB parts
				Concurrency: concurrency,
				RetryCount:  1,
			})

			uploader := &mockMultipartUploader{
				latencyPerPart: 25 * time.Millisecond,
			}

			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				data := strings.NewReader(testData)
				err := mgr.Upload(context.Background(), uploader, "bench", "key", data)
				if err != nil {
					b.Fatalf("Upload failed: %v", err)
				}
			}
		})
	}
}

// BenchmarkMemoryUsage measures memory usage during multipart uploads
func BenchmarkMemoryUsage(b *testing.B) {
	// Large test data to see memory impact
	testData := strings.Repeat("memory usage test data content ", 1024*100) // ~3MB

	b.Run("LargePartsLowConcurrency", func(b *testing.B) {
		mgr := New(&Config{
			PartSize:    1 * 1024 * 1024, // 1MB parts
			Concurrency: 2,
			RetryCount:  1,
		})

		uploader := &mockMultipartUploader{
			latencyPerPart: 10 * time.Millisecond,
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			data := strings.NewReader(testData)
			err := mgr.Upload(context.Background(), uploader, "bench", "key", data)
			if err != nil {
				b.Fatalf("Upload failed: %v", err)
			}
		}
	})

	b.Run("SmallPartsHighConcurrency", func(b *testing.B) {
		mgr := New(&Config{
			PartSize:    100 * 1024, // 100KB parts
			Concurrency: 8,
			RetryCount:  1,
		})

		uploader := &mockMultipartUploader{
			latencyPerPart: 10 * time.Millisecond,
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			data := strings.NewReader(testData)
			err := mgr.Upload(context.Background(), uploader, "bench", "key", data)
			if err != nil {
				b.Fatalf("Upload failed: %v", err)
			}
		}
	})
}

package benchmarks

import (
	"bytes"
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	_ "github.com/scalland/omnistore/drivers/filesystem"
	"github.com/scalland/omnistore/pkg/omnistore"
)

// BenchmarkPutGetDelete_File benchmarks basic file operations using filesystem driver
func BenchmarkPutGetDelete_File(b *testing.B) {
	// Create temporary directory for benchmark
	tmpDir := b.TempDir()
	dsn := "file://" + tmpDir

	client, err := omnistore.OpenFromDSN(context.Background(), dsn)
	if err != nil {
		b.Fatalf("Failed to open client: %v", err)
	}

	bucket := "benchmark"
	testData := bytes.Repeat([]byte("benchmark data content for testing purposes"), 100) // ~4KB

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		key := fmt.Sprintf("bench-object-%d", i)
		ctx := context.Background()

		// Put
		_, err := client.Put(ctx, bucket, key, bytes.NewReader(testData), nil)
		if err != nil {
			b.Fatalf("Put failed: %v", err)
		}

		// Get
		reader, _, err := client.Get(ctx, bucket, key)
		if err != nil {
			b.Fatalf("Get failed: %v", err)
		}
		reader.Close()

		// Delete
		err = client.Delete(ctx, bucket, key)
		if err != nil {
			b.Fatalf("Delete failed: %v", err)
		}
	}
}

// BenchmarkPutSizes_File benchmarks put operations with different data sizes
func BenchmarkPutSizes_File(b *testing.B) {
	tmpDir := b.TempDir()
	dsn := "file://" + tmpDir

	client, err := omnistore.OpenFromDSN(context.Background(), dsn)
	if err != nil {
		b.Fatalf("Failed to open client: %v", err)
	}

	bucket := "benchmark"
	sizes := []int{1024, 10 * 1024, 100 * 1024, 1024 * 1024} // 1KB, 10KB, 100KB, 1MB

	for _, size := range sizes {
		b.Run(fmt.Sprintf("Size%dB", size), func(b *testing.B) {
			testData := bytes.Repeat([]byte("x"), size)

			b.ResetTimer()
			b.ReportAllocs()
			b.SetBytes(int64(size))

			for i := 0; i < b.N; i++ {
				key := fmt.Sprintf("bench-size-%d-%d", size, i)
				ctx := context.Background()

				_, err := client.Put(ctx, bucket, key, bytes.NewReader(testData), nil)
				if err != nil {
					b.Fatalf("Put failed: %v", err)
				}

				// Clean up
				client.Delete(ctx, bucket, key)
			}
		})
	}
}

// BenchmarkList_File benchmarks list operations with different numbers of objects
func BenchmarkList_File(b *testing.B) {
	tmpDir := b.TempDir()
	dsn := "file://" + tmpDir

	client, err := omnistore.OpenFromDSN(context.Background(), dsn)
	if err != nil {
		b.Fatalf("Failed to open client: %v", err)
	}

	bucket := "benchmark"
	testData := []byte("benchmark data")
	ctx := context.Background()

	// Pre-populate with objects
	objectCounts := []int{10, 100, 1000}

	for _, count := range objectCounts {
		b.Run(fmt.Sprintf("Objects%d", count), func(b *testing.B) {
			// Setup - create objects
			for i := 0; i < count; i++ {
				key := fmt.Sprintf("list-bench-object-%d", i)
				_, err := client.Put(ctx, bucket, key, bytes.NewReader(testData), nil)
				if err != nil {
					b.Fatalf("Setup Put failed: %v", err)
				}
			}

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				_, err := client.List(ctx, bucket, &omnistore.ListOptions{})
				if err != nil {
					b.Fatalf("List failed: %v", err)
				}
			}

			b.StopTimer()

			// Cleanup
			for i := 0; i < count; i++ {
				key := fmt.Sprintf("list-bench-object-%d", i)
				client.Delete(ctx, bucket, key)
			}
		})
	}
}

// BenchmarkInterfaceCallOverhead benchmarks the overhead of interface calls
func BenchmarkInterfaceCallOverhead(b *testing.B) {
	tmpDir := b.TempDir()
	dsn := "file://" + tmpDir

	client, err := omnistore.OpenFromDSN(context.Background(), dsn)
	if err != nil {
		b.Fatalf("Failed to open client: %v", err)
	}

	b.Run("Caps", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = client.Caps()
		}
	})

	bucket := "benchmark"
	key := "overhead-test"
	ctx := context.Background()

	b.Run("Stat", func(b *testing.B) {
		// Setup - put one object
		testData := []byte("overhead test data")
		_, err := client.Put(ctx, bucket, key, bytes.NewReader(testData), nil)
		if err != nil {
			b.Fatalf("Setup Put failed: %v", err)
		}

		b.ResetTimer()
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			_, err := client.Stat(ctx, bucket, key)
			if err != nil {
				b.Fatalf("Stat failed: %v", err)
			}
		}

		b.StopTimer()
		client.Delete(ctx, bucket, key)
	})
}

// BenchmarkMiddlewareOverhead benchmarks the overhead of middleware layers
func BenchmarkMiddlewareOverhead(b *testing.B) {
	tmpDir := b.TempDir()
	dsn := "file://" + tmpDir

	baseClient, err := omnistore.OpenFromDSN(context.Background(), dsn)
	if err != nil {
		b.Fatalf("Failed to open client: %v", err)
	}

	// Test with various middleware combinations
	testCases := []struct {
		name   string
		client omnistore.Client
	}{
		{
			name:   "Base",
			client: baseClient,
		},
		{
			name:   "WithLogging",
			client: omnistore.WithLogging(&omnistore.NopLogger{})(baseClient),
		},
		{
			name:   "WithRateLimit",
			client: omnistore.WithRateLimit(10000, 1000)(baseClient),
		},
		{
			name:   "WithCache",
			client: omnistore.WithReadCache(100, 10*1024*1024)(baseClient),
		},
		{
			name:   "All",
			client: omnistore.WithReadCache(100, 10*1024*1024)(omnistore.WithRateLimit(10000, 1000)(omnistore.WithLogging(&omnistore.NopLogger{})(baseClient))),
		},
	}

	bucket := "middleware-bench"
	testData := []byte("middleware overhead test")

	for _, tc := range testCases {
		b.Run(tc.name, func(b *testing.B) {
			ctx := context.Background()

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				key := fmt.Sprintf("middleware-test-%d", i)

				// Put
				_, err := tc.client.Put(ctx, bucket, key, bytes.NewReader(testData), nil)
				if err != nil {
					b.Fatalf("Put failed: %v", err)
				}

				// Get
				reader, _, err := tc.client.Get(ctx, bucket, key)
				if err != nil {
					b.Fatalf("Get failed: %v", err)
				}
				reader.Close()

				// Delete
				err = tc.client.Delete(ctx, bucket, key)
				if err != nil {
					b.Fatalf("Delete failed: %v", err)
				}
			}
		})
	}
}

// BenchmarkConcurrentOperations benchmarks concurrent operations
func BenchmarkConcurrentOperations(b *testing.B) {
	tmpDir := b.TempDir()
	dsn := "file://" + tmpDir

	client, err := omnistore.OpenFromDSN(context.Background(), dsn)
	if err != nil {
		b.Fatalf("Failed to open client: %v", err)
	}

	bucket := "concurrent-bench"
	testData := []byte("concurrent test data")

	// Use atomic counter to ensure unique keys across goroutines
	var counter int64

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			// Create unique key for each operation to avoid conflicts
			id := atomic.AddInt64(&counter, 1)
			key := fmt.Sprintf("concurrent-object-%d", id)
			ctx := context.Background()

			_, err := client.Put(ctx, bucket, key, bytes.NewReader(testData), nil)
			if err != nil {
				b.Errorf("Put failed: %v", err)
				continue
			}

			reader, _, err := client.Get(ctx, bucket, key)
			if err != nil {
				b.Errorf("Get failed: %v", err)
				continue
			}
			reader.Close()

			err = client.Delete(ctx, bucket, key)
			if err != nil {
				b.Errorf("Delete failed: %v", err)
			}
		}
	})
}

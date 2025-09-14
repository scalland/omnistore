package omnistore_test

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	_ "github.com/scalland/omnistore/drivers/filesystem"
	"github.com/scalland/omnistore/pkg/omnistore"
)

// Example_basic demonstrates basic operations with the filesystem driver.
func Example_basic() {
	ctx := context.Background()

	// Open a filesystem-based client
	client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/omnistore-example")
	if err != nil {
		log.Fatal(err)
	}

	// Upload a file
	content := strings.NewReader("Hello, Omnistore!")
	bucket := "demo"
	key := "greeting.txt"

	meta, err := client.Put(ctx, bucket, key, content, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Uploaded %d bytes\n", meta.Size)

	// Get file metadata
	stat, err := client.Stat(ctx, bucket, key)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("File size: %d bytes\n", stat.Size)

	// Download the file
	reader, _, err := client.Get(ctx, bucket, key)
	if err != nil {
		log.Fatal(err)
	}
	defer reader.Close()

	// List objects
	page, err := client.List(ctx, bucket, &omnistore.ListOptions{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Found %d objects\n", len(page.Objects))

	// Delete the file
	err = client.Delete(ctx, bucket, key)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("File deleted successfully")

	// Output:
	// Uploaded 18 bytes
	// File size: 18 bytes
	// Found 1 objects
	// File deleted successfully
}

// Example_openFromDSN shows different ways to open clients using DSNs.
func Example_openFromDSN() {
	ctx := context.Background()

	// Filesystem storage
	fsClient, err := omnistore.OpenFromDSN(ctx, "file:///tmp/storage")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Filesystem client caps: %+v\n", fsClient.Caps())

	// The following examples would work if you have valid credentials:

	// S3 with credentials in DSN
	// s3Client, err := omnistore.OpenFromDSN(ctx, "s3://access:secret@us-west-2")

	// Google Drive with OAuth token
	// driveClient, err := omnistore.OpenFromDSN(ctx, "gdrive://token=oauth_token?folder_id=root")

	// OneDrive with OAuth token
	// onedriveClient, err := omnistore.OpenFromDSN(ctx, "onedrive://token=oauth_token")

	// Dropbox with access token
	// dropboxClient, err := omnistore.OpenFromDSN(ctx, "dropbox://token=access_token")

	// Output:
	// Filesystem client caps: {Presign:false Multipart:true ServerSideCopy:true Metadata:true}
}

// Example_middleware demonstrates using middleware for logging and metrics.
func Example_middleware() {
	ctx := context.Background()

	// Base client
	client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/middleware-example")
	if err != nil {
		log.Fatal(err)
	}

	// Add logging middleware
	logger := &omnistore.NopLogger{}
	client = omnistore.WithLogging(logger)(client)

	// Add rate limiting (100 requests per second, burst of 10)
	client = omnistore.WithRateLimit(100.0, 10)(client)

	// Add read caching (100 entries max, 10MB max, 5 minute TTL)
	client = omnistore.WithReadCache(100, 10*1024*1024)(client)

	// Now all operations go through the middleware stack
	content := strings.NewReader("test content")
	_, err = client.Put(ctx, "test-bucket", "test-key", content, nil)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("File uploaded through middleware stack")

	// Output:
	// File uploaded through middleware stack
}

// Example_errorHandling shows how to handle different types of errors.
func Example_errorHandling() {
	ctx := context.Background()

	client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/error-example")
	if err != nil {
		log.Fatal(err)
	}

	// Try to get a non-existent file
	_, _, err = client.Get(ctx, "test-bucket", "nonexistent.txt")
	if err != nil {
		if omnistore.Is(err, omnistore.ErrNotFound) {
			fmt.Println("File not found (expected)")
		} else {
			fmt.Printf("Other error: %v\n", err)
		}
	}

	// Try with an invalid key
	_, err = client.Put(ctx, "test-bucket", "../invalid", strings.NewReader("test"), nil)
	if err != nil {
		fmt.Println("Invalid key rejected")
	}

	// Output:
	// File not found (expected)
	// Invalid key rejected
}

// Example_progressTracking demonstrates progress callbacks for large uploads.
func Example_progressTracking() {
	ctx := context.Background()

	client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/progress-example")
	if err != nil {
		log.Fatal(err)
	}

	// Create some test data
	data := strings.NewReader(strings.Repeat("Hello, World! ", 100))

	// Set up progress tracking
	var lastProgress int64
	opts := &omnistore.PutOptions{
		Progress: func(transferred int64) {
			if transferred-lastProgress >= 100 || transferred == 1300 { // 100 * 13 chars
				fmt.Printf("Progress: %d bytes transferred\n", transferred)
				lastProgress = transferred
			}
		},
	}

	_, err = client.Put(ctx, "test-bucket", "large-file.txt", data, opts)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Upload completed")

	// Output:
	// Progress: 1300 bytes transferred
	// Upload completed
}

// Example_listOptions demonstrates different listing options.
func Example_listOptions() {
	ctx := context.Background()

	client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/list-example")
	if err != nil {
		log.Fatal(err)
	}

	bucket := "test-bucket"

	// Create some test files
	testFiles := []string{"docs/readme.txt", "docs/guide.pdf", "images/photo1.jpg", "images/photo2.jpg", "config.yaml"}
	for _, key := range testFiles {
		_, err := client.Put(ctx, bucket, key, strings.NewReader("test content"), nil)
		if err != nil {
			log.Fatal(err)
		}
	}

	// List all objects
	allObjects, err := client.List(ctx, bucket, &omnistore.ListOptions{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("All objects: %d\n", len(allObjects.Objects))

	// List with prefix filter
	docsObjects, err := client.List(ctx, bucket, &omnistore.ListOptions{
		Prefix: "docs/",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Objects with 'docs/' prefix: %d\n", len(docsObjects.Objects))

	// List with page size limit
	limitedObjects, err := client.List(ctx, bucket, &omnistore.ListOptions{
		PageSize: 2,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Limited to 2 objects: %d\n", len(limitedObjects.Objects))
	if limitedObjects.NextCursor != "" {
		fmt.Println("More results available")
	}

	// Cleanup
	for _, key := range testFiles {
		client.Delete(ctx, bucket, key)
	}

	// Output:
	// All objects: 5
	// Objects with 'docs/' prefix: 2
	// Limited to 2 objects: 2
	// More results available
}

// Example_capabilityDetection shows how to detect and use backend capabilities.
func Example_capabilityDetection() {
	ctx := context.Background()

	client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/caps-example")
	if err != nil {
		log.Fatal(err)
	}

	caps := client.Caps()
	fmt.Printf("Presign supported: %t\n", caps.Presign)
	fmt.Printf("Multipart supported: %t\n", caps.Multipart)
	fmt.Printf("Server-side copy supported: %t\n", caps.ServerSideCopy)
	fmt.Printf("Metadata supported: %t\n", caps.Metadata)

	// Use capabilities conditionally
	if caps.ServerSideCopy {
		// Server-side copy is available, use it for efficiency
		fmt.Println("Using server-side copy")
		// client.Copy(ctx, "bucket1", "file.txt", "bucket2", "file-copy.txt")
	} else {
		fmt.Println("Server-side copy not available, would use download+upload")
	}

	if caps.Metadata {
		// Custom metadata is supported
		opts := &omnistore.PutOptions{
			Metadata: map[string]string{
				"author":       "example-user",
				"content-type": "text/plain",
			},
		}
		_, err = client.Put(ctx, "test-bucket", "with-metadata.txt",
			strings.NewReader("content"), opts)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("File uploaded with custom metadata")

		// Cleanup
		client.Delete(ctx, "test-bucket", "with-metadata.txt")
	}

	// Output:
	// Presign supported: false
	// Multipart supported: true
	// Server-side copy supported: true
	// Metadata supported: true
	// Using server-side copy
	// File uploaded with custom metadata
}

// Example_helpers demonstrates the high-level convenience helpers.
func Example_helpers() {
	ctx := context.Background()

	client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/helpers-example")
	if err != nil {
		log.Fatal(err)
	}

	bucket := "test-bucket"

	// Put bytes directly
	_, err = omnistore.PutBytes(ctx, client, bucket, "data.txt", []byte("Hello, World!"), nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Bytes uploaded successfully")

	// Get bytes directly
	data, meta, err := omnistore.GetBytes(ctx, client, bucket, "data.txt")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Downloaded %d bytes: %s\n", meta.Size, string(data))

	// Note: PutFile and GetFile would work with actual files:
	// err = omnistore.PutFile(ctx, client, bucket, "uploaded.txt", "/path/to/local/file.txt", nil)
	// meta, err := omnistore.GetFile(ctx, client, bucket, "uploaded.txt", "/path/to/download/file.txt")

	// Cleanup
	client.Delete(ctx, bucket, "data.txt")

	// Output:
	// Bytes uploaded successfully
	// Downloaded 13 bytes: Hello, World!
}

// MyCustomDriver is an example custom driver implementation.
type MyCustomDriver struct{}

func (d *MyCustomDriver) Name() string {
	return "custom"
}

func (d *MyCustomDriver) Open(ctx context.Context, cfg any) (omnistore.Client, error) {
	// Initialize your custom client implementation
	// return &MyCustomClient{}, nil
	return nil, fmt.Errorf("example driver - not implemented")
}

// Example_customDriver shows how to register a custom driver.
func Example_customDriver() {
	// This is a conceptual example - you would implement a real driver

	// Register the driver
	driver := &MyCustomDriver{}
	omnistore.Register(driver)

	// Now you can use it
	ctx := context.Background()
	_, err := omnistore.OpenFromDSN(ctx, "custom://example-config")
	if err != nil {
		fmt.Printf("Custom driver error (expected): %v\n", err)
	}

	// Output:
	// Custom driver error (expected): omnistore: OpenFromDSN: failed to open client: example driver - not implemented
}

// Example_contextCancellation demonstrates context cancellation support.
func Example_contextCancellation() {
	baseCtx := context.Background()

	client, err := omnistore.OpenFromDSN(baseCtx, "file:///tmp/cancel-example")
	if err != nil {
		log.Fatal(err)
	}

	// Create a context with timeout
	ctx, cancel := context.WithTimeout(baseCtx, 50*time.Millisecond)
	defer cancel()

	// This operation should complete quickly
	content := strings.NewReader("quick operation")
	_, err = client.Put(ctx, "test-bucket", "quick.txt", content, nil)
	if err != nil {
		log.Printf("Quick operation failed: %v\n", err)
	} else {
		fmt.Println("Quick operation completed")
		// Cleanup
		client.Delete(baseCtx, "test-bucket", "quick.txt")
	}

	// Create a context that's already cancelled
	cancelledCtx, cancel := context.WithCancel(baseCtx)
	cancel() // Cancel immediately

	// This should fail due to cancelled context
	_, err = client.Put(cancelledCtx, "test-bucket", "cancelled.txt", strings.NewReader("test"), nil)
	if err != nil {
		fmt.Println("Cancelled operation failed as expected")
	}

	// Output:
	// Quick operation completed
	// Cancelled operation failed as expected
}

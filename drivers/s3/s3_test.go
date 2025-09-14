package s3

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// Skip tests if MinIO is not available
func skipIfNoMinIO(t *testing.T) {
	if os.Getenv("TEST_S3_ENDPOINT") == "" {
		t.Skip("Skipping S3 tests: set TEST_S3_ENDPOINT to enable")
	}
}

func getTestConfig() *Config {
	return &Config{
		Region:          getEnv("TEST_S3_REGION", "us-east-1"),
		Bucket:          getEnv("TEST_S3_BUCKET", "test-bucket"),
		AccessKeyID:     getEnv("TEST_S3_ACCESS_KEY", "minioadmin"),
		SecretAccessKey: getEnv("TEST_S3_SECRET_KEY", "minioadmin"),
		Endpoint:        getEnv("TEST_S3_ENDPOINT", ""),
		ForcePathStyle:  true, // Required for MinIO
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func setupTestClient(t *testing.T) *Client {
	skipIfNoMinIO(t)

	config := getTestConfig()
	driver := &Driver{}

	client, err := driver.Open(context.Background(), config)
	if err != nil {
		t.Fatalf("Failed to create S3 client: %v", err)
	}

	return client.(*Client)
}

func TestDriver_Name(t *testing.T) {
	driver := &Driver{}
	if driver.Name() != "s3" {
		t.Errorf("Expected driver name 's3', got %q", driver.Name())
	}
}

func TestDriver_Open(t *testing.T) {
	t.Run("with Config struct", func(t *testing.T) {
		config := &Config{
			Region:          "us-east-1",
			Bucket:          "test-bucket",
			AccessKeyID:     "test-key",
			SecretAccessKey: "test-secret",
		}

		driver := &Driver{}
		client, err := driver.Open(context.Background(), config)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		if client == nil {
			t.Errorf("Expected non-nil client")
		}
	})

	t.Run("with map config", func(t *testing.T) {
		config := map[string]string{
			"region":     "us-east-1",
			"bucket":     "test-bucket",
			"access_key": "test-key",
			"secret_key": "test-secret",
		}

		driver := &Driver{}
		client, err := driver.Open(context.Background(), config)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		if client == nil {
			t.Errorf("Expected non-nil client")
		}
	})

	t.Run("missing region", func(t *testing.T) {
		config := &Config{
			Bucket:          "test-bucket",
			AccessKeyID:     "test-key",
			SecretAccessKey: "test-secret",
		}

		driver := &Driver{}
		_, err := driver.Open(context.Background(), config)
		if err == nil {
			t.Errorf("Expected error for missing region")
		}
	})

	t.Run("missing bucket", func(t *testing.T) {
		config := &Config{
			Region:          "us-east-1",
			AccessKeyID:     "test-key",
			SecretAccessKey: "test-secret",
		}

		driver := &Driver{}
		_, err := driver.Open(context.Background(), config)
		if err == nil {
			t.Errorf("Expected error for missing bucket")
		}
	})
}

func TestClient_Put_Get_Delete(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket
	key := fmt.Sprintf("test-key-%d", time.Now().Unix())
	data := "test data content"

	// Test Put
	t.Run("put object", func(t *testing.T) {
		reader := strings.NewReader(data)
		opts := &omnistore.PutOptions{
			ContentType: "text/plain",
			Metadata:    map[string]string{"custom": "value"},
		}

		meta, err := client.Put(ctx, bucket, key, reader, opts)
		if err != nil {
			t.Fatalf("Put failed: %v", err)
		}

		if meta.ETag == "" {
			t.Errorf("Expected non-empty ETag")
		}
		if meta.ContentType != opts.ContentType {
			t.Errorf("Expected ContentType %q, got %q", opts.ContentType, meta.ContentType)
		}
	})

	// Test Get
	t.Run("get object", func(t *testing.T) {
		rc, meta, err := client.Get(ctx, bucket, key)
		if err != nil {
			t.Fatalf("Get failed: %v", err)
		}
		defer rc.Close()

		if meta.Size != int64(len(data)) {
			t.Errorf("Expected size %d, got %d", len(data), meta.Size)
		}

		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("Failed to read content: %v", err)
		}

		if string(content) != data {
			t.Errorf("Content mismatch: expected %q, got %q", data, string(content))
		}
	})

	// Test Stat
	t.Run("stat object", func(t *testing.T) {
		meta, err := client.Stat(ctx, bucket, key)
		if err != nil {
			t.Fatalf("Stat failed: %v", err)
		}

		if meta.Size != int64(len(data)) {
			t.Errorf("Expected size %d, got %d", len(data), meta.Size)
		}
		if meta.ETag == "" {
			t.Errorf("Expected non-empty ETag")
		}
	})

	// Test Delete
	t.Run("delete object", func(t *testing.T) {
		err := client.Delete(ctx, bucket, key)
		if err != nil {
			t.Fatalf("Delete failed: %v", err)
		}

		// Verify object is gone
		_, _, err = client.Get(ctx, bucket, key)
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound after delete, got %v", err)
		}
	})
}

func TestClient_List(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket
	prefix := fmt.Sprintf("test-list-%d", time.Now().Unix())

	// Create test objects
	testObjects := []string{
		prefix + "/file1.txt",
		prefix + "/file2.txt",
		prefix + "/dir1/file3.txt",
		prefix + "/dir1/file4.txt",
		prefix + "/dir2/file5.txt",
	}

	// Upload test objects
	for _, key := range testObjects {
		reader := strings.NewReader("test content")
		_, err := client.Put(ctx, bucket, key, reader, nil)
		if err != nil {
			t.Fatalf("Failed to put test object %s: %v", key, err)
		}
	}

	// Cleanup after test
	defer func() {
		for _, key := range testObjects {
			client.Delete(ctx, bucket, key)
		}
	}()

	t.Run("list all objects with prefix", func(t *testing.T) {
		opts := &omnistore.ListOptions{
			Prefix: prefix + "/",
		}

		objects, err := client.List(ctx, bucket, opts)
		if err != nil {
			t.Fatalf("List failed: %v", err)
		}

		if len(objects.Objects) != len(testObjects) {
			t.Errorf("Expected %d objects, got %d", len(testObjects), len(objects.Objects))
		}
	})

	t.Run("list with page size limit", func(t *testing.T) {
		opts := &omnistore.ListOptions{
			Prefix:   prefix + "/",
			PageSize: 3,
		}

		objects, err := client.List(ctx, bucket, opts)
		if err != nil {
			t.Fatalf("List failed: %v", err)
		}

		if len(objects.Objects) != 3 {
			t.Errorf("Expected 3 objects with page size limit, got %d", len(objects.Objects))
		}
	})

	t.Run("list with delimiter", func(t *testing.T) {
		opts := &omnistore.ListOptions{
			Prefix:    prefix + "/",
			Delimiter: "/",
		}

		objects, err := client.List(ctx, bucket, opts)
		if err != nil {
			t.Fatalf("List failed: %v", err)
		}

		// Should get files at root level only
		expectedCount := 2 // file1.txt, file2.txt
		if len(objects.Objects) != expectedCount {
			t.Errorf("Expected %d objects with delimiter, got %d", expectedCount, len(objects.Objects))
		}
	})
}

func TestClient_Copy(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket
	srcKey := fmt.Sprintf("test-src-%d", time.Now().Unix())
	dstKey := fmt.Sprintf("test-dst-%d", time.Now().Unix())
	data := "test copy content"

	// Create source object
	reader := strings.NewReader(data)
	_, err := client.Put(ctx, bucket, srcKey, reader, nil)
	if err != nil {
		t.Fatalf("Failed to create source object: %v", err)
	}

	// Cleanup
	defer func() {
		client.Delete(ctx, bucket, srcKey)
		client.Delete(ctx, bucket, dstKey)
	}()

	t.Run("copy object", func(t *testing.T) {
		meta, err := client.Copy(ctx, bucket, srcKey, bucket, dstKey)
		if err != nil {
			t.Fatalf("Copy failed: %v", err)
		}

		if meta.ETag == "" {
			t.Errorf("Expected non-empty ETag")
		}

		// Verify destination exists
		rc, _, err := client.Get(ctx, bucket, dstKey)
		if err != nil {
			t.Fatalf("Failed to get copied object: %v", err)
		}
		defer rc.Close()

		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("Failed to read copied content: %v", err)
		}

		if string(content) != data {
			t.Errorf("Copied content mismatch: expected %q, got %q", data, string(content))
		}
	})
}

func TestClient_Multipart(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket
	key := fmt.Sprintf("test-multipart-%d", time.Now().Unix())

	// Cleanup
	defer func() {
		client.Delete(ctx, bucket, key)
	}()

	t.Run("multipart upload", func(t *testing.T) {
		// Initiate upload
		uploadID, err := client.MultipartUpload(ctx, bucket, key, &omnistore.PutOptions{
			ContentType: "text/plain",
		})
		if err != nil {
			t.Fatalf("MultipartUpload failed: %v", err)
		}

		if uploadID == "" {
			t.Errorf("Expected non-empty upload ID")
		}

		// Upload parts
		part1Data := "first part data"
		part1ETag, err := client.MultipartUploadPart(ctx, bucket, key, uploadID, 1, strings.NewReader(part1Data))
		if err != nil {
			t.Fatalf("MultipartUploadPart 1 failed: %v", err)
		}

		part2Data := "second part data"
		part2ETag, err := client.MultipartUploadPart(ctx, bucket, key, uploadID, 2, strings.NewReader(part2Data))
		if err != nil {
			t.Fatalf("MultipartUploadPart 2 failed: %v", err)
		}

		// Complete upload
		parts := []string{part1ETag, part2ETag}
		meta, err := client.MultipartComplete(ctx, bucket, key, uploadID, parts)
		if err != nil {
			t.Fatalf("MultipartComplete failed: %v", err)
		}

		if meta.ETag == "" {
			t.Errorf("Expected non-empty ETag after multipart complete")
		}

		// Verify final object
		rc, _, err := client.Get(ctx, bucket, key)
		if err != nil {
			t.Fatalf("Get after multipart failed: %v", err)
		}
		defer rc.Close()

		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("Failed to read multipart content: %v", err)
		}

		expectedContent := part1Data + part2Data
		if string(content) != expectedContent {
			t.Errorf("Multipart content mismatch: expected %q, got %q", expectedContent, string(content))
		}
	})

	t.Run("multipart abort", func(t *testing.T) {
		uploadID, err := client.MultipartUpload(ctx, bucket, key+"_abort", nil)
		if err != nil {
			t.Fatalf("MultipartUpload failed: %v", err)
		}

		// Upload a part
		_, err = client.MultipartUploadPart(ctx, bucket, key+"_abort", uploadID, 1, strings.NewReader("test data"))
		if err != nil {
			t.Fatalf("MultipartUploadPart failed: %v", err)
		}

		// Abort the upload
		err = client.MultipartAbort(ctx, bucket, key+"_abort", uploadID)
		if err != nil {
			t.Fatalf("MultipartAbort failed: %v", err)
		}

		// Verify the object doesn't exist
		_, _, err = client.Get(ctx, bucket, key+"_abort")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound after abort, got %v", err)
		}
	})
}

func TestClient_Presign(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket
	key := fmt.Sprintf("test-presign-%d", time.Now().Unix())

	t.Run("presign get URL", func(t *testing.T) {
		// Create an object first
		reader := strings.NewReader("presign test data")
		_, err := client.Put(ctx, bucket, key, reader, nil)
		if err != nil {
			t.Fatalf("Failed to create object for presign test: %v", err)
		}
		defer client.Delete(ctx, bucket, key)

		opts := &omnistore.PresignOptions{
			Expiry: 5 * time.Minute,
		}

		presignedURL, err := client.PresignGet(ctx, bucket, key, opts)
		if err != nil {
			t.Fatalf("PresignGet failed: %v", err)
		}

		if presignedURL == nil {
			t.Errorf("Expected non-nil presigned URL")
		}

		if !strings.Contains(presignedURL.String(), bucket) {
			t.Errorf("Expected presigned URL to contain bucket name")
		}
	})

	t.Run("presign put URL", func(t *testing.T) {
		opts := &omnistore.PresignOptions{
			Expiry:      5 * time.Minute,
			ContentType: "text/plain",
		}

		presignedURL, err := client.PresignPut(ctx, bucket, key+"_put", opts)
		if err != nil {
			t.Fatalf("PresignPut failed: %v", err)
		}

		if presignedURL == nil {
			t.Errorf("Expected non-nil presigned URL")
		}

		if !strings.Contains(presignedURL.String(), bucket) {
			t.Errorf("Expected presigned URL to contain bucket name")
		}
	})
}

func TestClient_ErrorMapping(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket

	t.Run("not found error", func(t *testing.T) {
		_, _, err := client.Get(ctx, bucket, "non-existent-key")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound, got %v", err)
		}

		// Check it's properly wrapped
		omnistoreErr := omnistore.AsErr(err)
		if omnistoreErr == nil {
			t.Errorf("Expected omnistore.Error")
		}
		if omnistoreErr != nil && omnistoreErr.Op != "Get" {
			t.Errorf("Expected Op=Get, got %q", omnistoreErr.Op)
		}
	})

	t.Run("stat not found", func(t *testing.T) {
		_, err := client.Stat(ctx, bucket, "non-existent-key")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound for Stat, got %v", err)
		}
	})
}

func TestClient_ChecksumSupport(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket
	key := fmt.Sprintf("test-checksum-%d", time.Now().Unix())
	data := "checksum test data"

	defer client.Delete(ctx, bucket, key)

	t.Run("put with MD5 checksum", func(t *testing.T) {
		// Calculate MD5
		md5Hash := fmt.Sprintf("%x", md5.Sum([]byte(data)))

		reader := strings.NewReader(data)
		opts := &omnistore.PutOptions{
			Checksum: md5Hash,
		}

		_, err := client.Put(ctx, bucket, key, reader, opts)
		if err != nil {
			t.Fatalf("Put with MD5 checksum failed: %v", err)
		}
	})

	// Clean up for next test
	client.Delete(ctx, bucket, key)

	t.Run("put with SHA256 checksum", func(t *testing.T) {
		// Calculate SHA256
		sha256Hash := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))

		reader := strings.NewReader(data)
		opts := &omnistore.PutOptions{
			Checksum: sha256Hash,
		}

		_, err := client.Put(ctx, bucket, key, reader, opts)
		if err != nil {
			t.Fatalf("Put with SHA256 checksum failed: %v", err)
		}
	})
}

func TestClient_ConditionalPut(t *testing.T) {
	client := setupTestClient(t)
	ctx := context.Background()

	bucket := client.bucket
	key := fmt.Sprintf("test-conditional-%d", time.Now().Unix())
	data := "conditional test data"

	defer client.Delete(ctx, bucket, key)

	t.Run("put with IfNoneMatch succeeds first time", func(t *testing.T) {
		reader := strings.NewReader(data)
		opts := &omnistore.PutOptions{
			IfNoneMatch: true,
		}

		_, err := client.Put(ctx, bucket, key, reader, opts)
		if err != nil {
			t.Fatalf("First conditional put failed: %v", err)
		}
	})

	t.Run("put with IfNoneMatch fails second time", func(t *testing.T) {
		reader := strings.NewReader("different data")
		opts := &omnistore.PutOptions{
			IfNoneMatch: true,
		}

		_, err := client.Put(ctx, bucket, key, reader, opts)
		if err == nil {
			t.Errorf("Expected error for conditional put on existing object")
		}

		// Should be a precondition failed error
		if !omnistore.Is(err, omnistore.ErrPreconditionFailed) {
			t.Errorf("Expected ErrPreconditionFailed, got %v", err)
		}
	})
}

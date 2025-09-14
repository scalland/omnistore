package filesystem

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

func setupTestClient(t *testing.T) (*Client, string) {
	tempDir, err := os.MkdirTemp("", "filesystem-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}

	driver := &Driver{}
	config := &Config{BasePath: tempDir}

	client, err := driver.Open(context.Background(), config)
	if err != nil {
		os.RemoveAll(tempDir)
		t.Fatalf("Failed to open client: %v", err)
	}

	return client.(*Client), tempDir
}

func cleanup(tempDir string) {
	os.RemoveAll(tempDir)
}

func TestDriver_Name(t *testing.T) {
	driver := &Driver{}
	if driver.Name() != "file" {
		t.Errorf("Expected driver name 'file', got %q", driver.Name())
	}
}

func TestDriver_Open(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "filesystem-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer cleanup(tempDir)

	driver := &Driver{}

	t.Run("with Config struct", func(t *testing.T) {
		config := &Config{BasePath: tempDir}
		client, err := driver.Open(context.Background(), config)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		if client == nil {
			t.Errorf("Expected non-nil client")
		}
	})

	t.Run("with map config", func(t *testing.T) {
		config := map[string]string{"path": tempDir}
		client, err := driver.Open(context.Background(), config)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		if client == nil {
			t.Errorf("Expected non-nil client")
		}
	})

	t.Run("with empty base path", func(t *testing.T) {
		config := &Config{BasePath: ""}
		_, err := driver.Open(context.Background(), config)
		if err == nil {
			t.Errorf("Expected error for empty base path")
		}
	})

	t.Run("with invalid config type", func(t *testing.T) {
		_, err := driver.Open(context.Background(), "invalid")
		if err == nil {
			t.Errorf("Expected error for invalid config type")
		}
	})
}

func TestClient_Put(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"
	key := "test-key"
	data := "test data content"

	t.Run("basic put", func(t *testing.T) {
		reader := strings.NewReader(data)
		meta, err := client.Put(ctx, bucket, key, reader, nil)
		if err != nil {
			t.Fatalf("Put failed: %v", err)
		}

		if meta.Size != int64(len(data)) {
			t.Errorf("Expected size %d, got %d", len(data), meta.Size)
		}

		// Verify file exists
		expectedPath := filepath.Join(tempDir, bucket, key)
		if _, err := os.Stat(expectedPath); os.IsNotExist(err) {
			t.Errorf("File was not created at expected path: %s", expectedPath)
		}

		// Verify content
		content, err := os.ReadFile(expectedPath)
		if err != nil {
			t.Fatalf("Failed to read file: %v", err)
		}
		if string(content) != data {
			t.Errorf("File content mismatch: expected %q, got %q", data, string(content))
		}
	})

	t.Run("put with options", func(t *testing.T) {
		opts := &omnistore.PutOptions{
			ContentType: "text/plain",
			Metadata:    map[string]string{"custom": "value"},
		}

		reader := strings.NewReader(data)
		meta, err := client.Put(ctx, bucket, "test-with-opts", reader, opts)
		if err != nil {
			t.Fatalf("Put with options failed: %v", err)
		}

		if meta.ContentType != opts.ContentType {
			t.Errorf("Expected content type %q, got %q", opts.ContentType, meta.ContentType)
		}

		if meta.Custom["custom"] != "value" {
			t.Errorf("Expected custom metadata 'value', got %q", meta.Custom["custom"])
		}
	})

	t.Run("put with IfNoneMatch", func(t *testing.T) {
		// First put should succeed
		reader1 := strings.NewReader(data)
		opts := &omnistore.PutOptions{IfNoneMatch: true}
		_, err := client.Put(ctx, bucket, "ifnonematch-test", reader1, opts)
		if err != nil {
			t.Fatalf("First put failed: %v", err)
		}

		// Second put should fail
		reader2 := strings.NewReader("different data")
		_, err = client.Put(ctx, bucket, "ifnonematch-test", reader2, opts)
		if !omnistore.Is(err, omnistore.ErrAlreadyExists) {
			t.Errorf("Expected ErrAlreadyExists, got %v", err)
		}
	})
}

func TestClient_Get(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"
	key := "test-key"
	data := "test data content"

	// Put a file first
	reader := strings.NewReader(data)
	_, err := client.Put(ctx, bucket, key, reader, nil)
	if err != nil {
		t.Fatalf("Setup put failed: %v", err)
	}

	t.Run("basic get", func(t *testing.T) {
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

	t.Run("get non-existent file", func(t *testing.T) {
		_, _, err := client.Get(ctx, bucket, "non-existent")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound, got %v", err)
		}
	})
}

func TestClient_Delete(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"
	key := "test-key"
	data := "test data content"

	// Put a file first
	reader := strings.NewReader(data)
	_, err := client.Put(ctx, bucket, key, reader, nil)
	if err != nil {
		t.Fatalf("Setup put failed: %v", err)
	}

	t.Run("basic delete", func(t *testing.T) {
		err := client.Delete(ctx, bucket, key)
		if err != nil {
			t.Fatalf("Delete failed: %v", err)
		}

		// Verify file is gone
		expectedPath := filepath.Join(tempDir, bucket, key)
		if _, err := os.Stat(expectedPath); !os.IsNotExist(err) {
			t.Errorf("File should have been deleted")
		}
	})

	t.Run("delete non-existent file", func(t *testing.T) {
		err := client.Delete(ctx, bucket, "non-existent")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound, got %v", err)
		}
	})
}

func TestClient_Stat(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"
	key := "test-key"
	data := "test data content"

	// Put a file first
	reader := strings.NewReader(data)
	_, err := client.Put(ctx, bucket, key, reader, nil)
	if err != nil {
		t.Fatalf("Setup put failed: %v", err)
	}

	t.Run("basic stat", func(t *testing.T) {
		meta, err := client.Stat(ctx, bucket, key)
		if err != nil {
			t.Fatalf("Stat failed: %v", err)
		}

		if meta.Size != int64(len(data)) {
			t.Errorf("Expected size %d, got %d", len(data), meta.Size)
		}

		// Check that LastModified is reasonable
		if time.Since(meta.LastModified) > time.Minute {
			t.Errorf("LastModified seems too old: %v", meta.LastModified)
		}
	})

	t.Run("stat non-existent file", func(t *testing.T) {
		_, err := client.Stat(ctx, bucket, "non-existent")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound, got %v", err)
		}
	})
}

func TestClient_List(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"

	// Set up test files
	testFiles := map[string]string{
		"file1.txt":          "content1",
		"file2.txt":          "content2",
		"dir1/file3.txt":     "content3",
		"dir1/file4.txt":     "content4",
		"dir2/file5.txt":     "content5",
		"dir1/sub/file6.txt": "content6",
	}

	for key, content := range testFiles {
		reader := strings.NewReader(content)
		_, err := client.Put(ctx, bucket, key, reader, nil)
		if err != nil {
			t.Fatalf("Setup put failed for %s: %v", key, err)
		}
	}

	t.Run("list all files", func(t *testing.T) {
		objects, err := client.List(ctx, bucket, nil)
		if err != nil {
			t.Fatalf("List failed: %v", err)
		}

		if len(objects.Objects) != len(testFiles) {
			t.Errorf("Expected %d objects, got %d", len(testFiles), len(objects.Objects))
		}
	})

	t.Run("list with prefix", func(t *testing.T) {
		opts := &omnistore.ListOptions{Prefix: "dir1/"}
		objects, err := client.List(ctx, bucket, opts)
		if err != nil {
			t.Fatalf("List with prefix failed: %v", err)
		}

		expectedCount := 3 // dir1/file3.txt, dir1/file4.txt, dir1/sub/file6.txt
		if len(objects.Objects) != expectedCount {
			t.Errorf("Expected %d objects with prefix 'dir1/', got %d", expectedCount, len(objects.Objects))
		}

		// Check that all returned objects have the prefix
		for _, obj := range objects.Objects {
			key := obj.Custom["key"].(string)
			if !strings.HasPrefix(key, "dir1/") {
				t.Errorf("Object %s doesn't have prefix 'dir1/'", key)
			}
		}
	})

	t.Run("list with page size", func(t *testing.T) {
		opts := &omnistore.ListOptions{PageSize: 3}
		objects, err := client.List(ctx, bucket, opts)
		if err != nil {
			t.Fatalf("List with page size failed: %v", err)
		}

		if len(objects.Objects) != 3 {
			t.Errorf("Expected 3 objects with page size limit, got %d", len(objects.Objects))
		}
	})

	t.Run("list with delimiter (non-recursive)", func(t *testing.T) {
		opts := &omnistore.ListOptions{
			Delimiter: "/",
			Recursive: false,
		}
		objects, err := client.List(ctx, bucket, opts)
		if err != nil {
			t.Fatalf("List with delimiter failed: %v", err)
		}

		// Should only get files at root level (file1.txt, file2.txt)
		expectedCount := 2
		if len(objects.Objects) != expectedCount {
			t.Errorf("Expected %d objects with delimiter, got %d", expectedCount, len(objects.Objects))
		}
	})
}

func TestClient_Copy(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	srcBucket := "src-bucket"
	srcKey := "src-key"
	dstBucket := "dst-bucket"
	dstKey := "dst-key"
	data := "test data content"

	// Put source file
	reader := strings.NewReader(data)
	_, err := client.Put(ctx, srcBucket, srcKey, reader, nil)
	if err != nil {
		t.Fatalf("Setup put failed: %v", err)
	}

	t.Run("basic copy", func(t *testing.T) {
		meta, err := client.Copy(ctx, srcBucket, srcKey, dstBucket, dstKey)
		if err != nil {
			t.Fatalf("Copy failed: %v", err)
		}

		if meta.Size != int64(len(data)) {
			t.Errorf("Expected size %d, got %d", len(data), meta.Size)
		}

		// Verify destination file exists and has correct content
		rc, _, err := client.Get(ctx, dstBucket, dstKey)
		if err != nil {
			t.Fatalf("Get destination failed: %v", err)
		}
		defer rc.Close()

		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("Failed to read destination content: %v", err)
		}

		if string(content) != data {
			t.Errorf("Destination content mismatch: expected %q, got %q", data, string(content))
		}

		// Verify source still exists
		_, _, err = client.Get(ctx, srcBucket, srcKey)
		if err != nil {
			t.Errorf("Source file should still exist: %v", err)
		}
	})

	t.Run("copy non-existent source", func(t *testing.T) {
		_, err := client.Copy(ctx, srcBucket, "non-existent", dstBucket, "dest")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound, got %v", err)
		}
	})
}

func TestClient_Multipart(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"
	key := "multipart-key"

	t.Run("multipart upload", func(t *testing.T) {
		// Initiate upload
		uploadID, err := client.MultipartUpload(ctx, bucket, key, nil)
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

		expectedContent := part1Data + part2Data
		if meta.Size != int64(len(expectedContent)) {
			t.Errorf("Expected size %d, got %d", len(expectedContent), meta.Size)
		}

		// Verify final content
		rc, _, err := client.Get(ctx, bucket, key)
		if err != nil {
			t.Fatalf("Get after multipart failed: %v", err)
		}
		defer rc.Close()

		content, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("Failed to read multipart content: %v", err)
		}

		if string(content) != expectedContent {
			t.Errorf("Multipart content mismatch: expected %q, got %q", expectedContent, string(content))
		}
	})

	t.Run("multipart abort", func(t *testing.T) {
		uploadID, err := client.MultipartUpload(ctx, bucket, "abort-test", nil)
		if err != nil {
			t.Fatalf("MultipartUpload failed: %v", err)
		}

		// Upload a part
		_, err = client.MultipartUploadPart(ctx, bucket, "abort-test", uploadID, 1, strings.NewReader("test data"))
		if err != nil {
			t.Fatalf("MultipartUploadPart failed: %v", err)
		}

		// Abort the upload
		err = client.MultipartAbort(ctx, bucket, "abort-test", uploadID)
		if err != nil {
			t.Fatalf("MultipartAbort failed: %v", err)
		}

		// Verify the file doesn't exist
		_, _, err = client.Get(ctx, bucket, "abort-test")
		if !omnistore.Is(err, omnistore.ErrNotFound) {
			t.Errorf("Expected ErrNotFound after abort, got %v", err)
		}
	})
}

func TestClient_Presign(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"
	key := "test-key"

	t.Run("presign get returns error", func(t *testing.T) {
		_, err := client.PresignGet(ctx, bucket, key, nil)
		if err == nil {
			t.Errorf("Expected error for presign get")
		}
	})

	t.Run("presign put returns error", func(t *testing.T) {
		_, err := client.PresignPut(ctx, bucket, key, nil)
		if err == nil {
			t.Errorf("Expected error for presign put")
		}
	})
}

func TestClient_PathTraversalProtection(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()
	bucket := "test-bucket"
	data := "test data"

	testCases := []struct {
		name        string
		key         string
		expectError bool
	}{
		{
			name:        "normal key",
			key:         "normal/path/file.txt",
			expectError: false,
		},
		{
			name:        "key with dot",
			key:         "path/./file.txt",
			expectError: true, // CleanKey now rejects current directory references
		},
		{
			name:        "relative parent directory",
			key:         "../outside.txt",
			expectError: true,
		},
		{
			name:        "nested parent directory",
			key:         "path/../../outside.txt",
			expectError: true,
		},
		{
			name:        "absolute path",
			key:         "/etc/passwd",
			expectError: false, // CleanKey removes leading slash, becomes "etc/passwd"
		},
		{
			name:        "mixed traversal",
			key:         "safe/../../../etc/passwd",
			expectError: true,
		},
		{
			name:        "windows style path",
			key:         "..\\outside.txt",
			expectError: false, // CleanKey treats backslashes as literal characters
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := strings.NewReader(data)
			_, err := client.Put(ctx, bucket, tc.key, reader, nil)

			if tc.expectError {
				if err == nil {
					t.Errorf("Expected error for key %q, but put succeeded", tc.key)
				}
			} else {
				if err != nil {
					t.Errorf("Expected success for key %q, but got error: %v", tc.key, err)
				}
				// Clean up if successful
				client.Delete(ctx, bucket, tc.key)
			}
		})
	}

	// Test that legitimate files are stored in the correct location
	t.Run("verify file location", func(t *testing.T) {
		key := "subdir/file.txt"
		reader := strings.NewReader(data)
		_, err := client.Put(ctx, bucket, key, reader, nil)
		if err != nil {
			t.Fatalf("Put failed: %v", err)
		}

		expectedPath := filepath.Join(tempDir, bucket, "subdir", "file.txt")
		if _, err := os.Stat(expectedPath); os.IsNotExist(err) {
			t.Errorf("File not found at expected location: %s", expectedPath)
		}

		// Verify it's not outside the base directory
		absExpected, _ := filepath.Abs(expectedPath)
		absBase, _ := filepath.Abs(tempDir)
		if !strings.HasPrefix(absExpected, absBase) {
			t.Errorf("File created outside base directory: %s not under %s", absExpected, absBase)
		}
	})
}

func TestClient_ErrorHandling(t *testing.T) {
	client, tempDir := setupTestClient(t)
	defer cleanup(tempDir)

	ctx := context.Background()

	t.Run("operations on invalid bucket/key return proper errors", func(t *testing.T) {
		// Test with path traversal key
		_, _, err := client.Get(ctx, "bucket", "../outside")
		if err == nil {
			t.Errorf("Expected error for path traversal in Get")
		}

		// Check that it's an omnistore Error
		omnistoreErr := omnistore.AsErr(err)
		if omnistoreErr == nil {
			t.Errorf("Expected omnistore.Error, got %T", err)
		}
		if omnistoreErr != nil && omnistoreErr.Op != "normalizeKey" {
			t.Errorf("Expected Op='normalizeKey', got %q", omnistoreErr.Op)
		}

		// The underlying error should mention path traversal
		if !strings.Contains(err.Error(), "traversal") {
			t.Errorf("Expected path traversal error message, got: %v", err)
		}
	})

	t.Run("context cancellation", func(t *testing.T) {
		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		reader := strings.NewReader("test data")
		_, err := client.Put(cancelledCtx, "bucket", "key", reader, nil)
		if err == nil {
			t.Errorf("Expected error for cancelled context")
		}
		// Note: the exact error depends on timing, so we don't assert the specific error type
	})
}

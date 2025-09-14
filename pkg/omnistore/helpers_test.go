package omnistore

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopy(t *testing.T) {
	// Setup a temporary directory for the filesystem driver
	basePath1 := t.TempDir()
	basePath2 := t.TempDir()

	// Create two filesystem clients to simulate same-client and cross-client copies
	client1, err := newTestFilesystemClient(basePath1)
	if err != nil {
		t.Fatalf("failed to create test client 1: %v", err)
	}
	client2, err := newTestFilesystemClient(basePath2)
	if err != nil {
		t.Fatalf("failed to create test client 2: %v", err)
	}

	ctx := context.Background()
	srcBucket, srcKey := "bucket-a", "source.txt"
	content := "hello world"

	// Put an object into the first client
	_, err = client1.Put(ctx, srcBucket, srcKey, strings.NewReader(content), nil)
	if err != nil {
		t.Fatalf("failed to put initial object: %v", err)
	}

	t.Run("SameClient_SameBucket", func(t *testing.T) {
		dstKey := "dest-same-bucket.txt"
		_, err := client1.Copy(ctx, srcBucket, srcKey, srcBucket, dstKey)
		if err != nil {
			t.Fatalf("Copy failed: %v", err)
		}

		// Verify
		data, _, err := GetBytes(ctx, client1, srcBucket, dstKey)
		if err != nil {
			t.Fatalf("GetBytes failed: %v", err)
		}
		if string(data) != content {
			t.Errorf("expected content %q, got %q", content, string(data))
		}
	})

	t.Run("SameClient_CrossBucket", func(t *testing.T) {
		dstBucket, dstKey := "bucket-b", "dest-cross-bucket.txt"
		_, err := client1.Copy(ctx, srcBucket, srcKey, dstBucket, dstKey)
		if err != nil {
			t.Fatalf("Copy failed: %v", err)
		}

		// Verify
		data, _, err := GetBytes(ctx, client1, dstBucket, dstKey)
		if err != nil {
			t.Fatalf("GetBytes failed: %v", err)
		}
		if string(data) != content {
			t.Errorf("expected content %q, got %q", content, string(data))
		}
	})

	t.Run("CrossClient_CopyBetweenClients", func(t *testing.T) {
		dstBucket, dstKey := "bucket-c", "dest-cross-client.txt"
		_, err := CopyBetweenClients(ctx, client1, srcBucket, srcKey, client2, dstBucket, dstKey, nil)
		if err != nil {
			t.Fatalf("CopyBetweenClients failed: %v", err)
		}

		// Verify
		data, _, err := GetBytes(ctx, client2, dstBucket, dstKey)
		if err != nil {
			t.Fatalf("GetBytes failed: %v", err)
		}
		if string(data) != content {
			t.Errorf("expected content %q, got %q", content, string(data))
		}
	})
}

// newTestFilesystemClient is a test helper to create a filesystem client.
// It's a simplified version of what might be in filesystem_test.go
func newTestFilesystemClient(basePath string) (Client, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, err
	}
	return &filesystemClient{
		basePath: filepath.Clean(basePath),
	}, nil
}

// Re-defining a minimal filesystem client here to avoid import cycles
// or making the filesystem driver's client public. In a real scenario,
// this might live in filesystem_test.go and be used via a test helper package.
type filesystemClient struct {
	basePath string
	Client   // Embed the interface to satisfy it, while overriding methods.
}

func (c *filesystemClient) getFullPath(bucket, key string) (string, error) {
	// Basic path cleaning, not as robust as the real driver
	cleanBucket := filepath.Clean(bucket)
	cleanKey := filepath.Clean(key)
	if strings.HasPrefix(cleanBucket, "..") || strings.HasPrefix(cleanKey, "..") {
		return "", os.ErrInvalid
	}
	return filepath.Join(c.basePath, cleanBucket, cleanKey), nil
}

func (c *filesystemClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	fullPath, err := c.getFullPath(bucket, key)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return nil, err
	}
	f, err := os.Create(fullPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	size, err := io.Copy(f, data)
	if err != nil {
		return nil, err
	}
	info, _ := f.Stat()
	return &ObjectMeta{Size: size, LastModified: info.ModTime()}, nil
}

func (c *filesystemClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	fullPath, err := c.getFullPath(bucket, key)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, nil, err
	}
	info, _ := f.Stat()
	return f, &ObjectMeta{Size: info.Size(), LastModified: info.ModTime()}, nil
}

func (c *filesystemClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	srcPath, err := c.getFullPath(srcBucket, srcKey)
	if err != nil {
		return nil, err
	}
	dstPath, err := c.getFullPath(dstBucket, dstKey)
	if err != nil {
		return nil, err
	}

	srcFile, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer srcFile.Close()

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return nil, err
	}
	dstFile, err := os.Create(dstPath)
	if err != nil {
		return nil, err
	}
	defer dstFile.Close()

	size, err := io.Copy(dstFile, srcFile)
	if err != nil {
		return nil, err
	}
	info, _ := dstFile.Stat()
	return &ObjectMeta{Size: size, LastModified: info.ModTime()}, nil
}

func (c *filesystemClient) Caps() Capabilities {
	return Capabilities{ServerSideCopy: true}
}

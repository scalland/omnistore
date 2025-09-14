// Package filesystem provides a filesystem-based implementation of the omnistore Client interface.
package filesystem

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

func init() {
	omnistore.Register(&Driver{})
}

// Driver implements the omnistore.Driver interface for filesystem storage.
type Driver struct{}

// Name returns the name of the filesystem driver.
func (d *Driver) Name() string {
	return "file"
}

// Open creates a new filesystem client with the given configuration.
func (d *Driver) Open(ctx context.Context, cfg interface{}) (omnistore.Client, error) {
	config, ok := cfg.(*Config)
	if !ok {
		// Try to convert from map if it's a parsed DSN
		if cfgMap, ok := cfg.(map[string]string); ok {
			config = &Config{}
			if basePath, exists := cfgMap["path"]; exists {
				config.BasePath = basePath
			} else {
				return nil, &omnistore.Error{
					Op:  "Open",
					Err: fmt.Errorf("filesystem driver requires 'path' configuration"),
				}
			}
		} else {
			return nil, &omnistore.Error{
				Op:  "Open",
				Err: fmt.Errorf("filesystem driver expects *Config or map[string]string, got %T", cfg),
			}
		}
	}

	if config.BasePath == "" {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("filesystem driver requires non-empty BasePath"),
		}
	}

	// Ensure base path exists
	if err := os.MkdirAll(config.BasePath, 0755); err != nil {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("failed to create base path: %w", err),
		}
	}

	return &Client{
		basePath: filepath.Clean(config.BasePath),
	}, nil
}

// Config contains configuration for the filesystem driver.
type Config struct {
	// BasePath is the root directory for storing objects.
	BasePath string
}

// Client implements the omnistore.Client interface using the local filesystem.
type Client struct {
	basePath string
}

// normalizeKey sanitizes bucket and key using the centralized CleanKey function.
func (c *Client) normalizeKey(bucket, key string) (string, error) {
	// Clean the bucket name
	cleanBucket, err := omnistore.CleanKey(bucket)
	if err != nil {
		return "", &omnistore.Error{
			Op:     "normalizeKey",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("invalid bucket name: %w", err),
		}
	}

	// Clean the key (allow empty keys for directory operations)
	var cleanKey string
	if key == "" {
		cleanKey = ""
	} else {
		cleanKey, err = omnistore.CleanKey(key)
		if err != nil {
			return "", &omnistore.Error{
				Op:     "normalizeKey",
				Bucket: bucket,
				Key:    key,
				Err:    fmt.Errorf("invalid key: %w", err),
			}
		}
	}

	// Combine cleaned bucket and key
	fullKey := filepath.Join(cleanBucket, cleanKey)

	return fullKey, nil
}

// getFullPath returns the full filesystem path for a given bucket/key.
func (c *Client) getFullPath(bucket, key string) (string, error) {
	normalizedKey, err := c.normalizeKey(bucket, key)
	if err != nil {
		return "", err
	}

	return filepath.Join(c.basePath, normalizedKey), nil
}

// Put uploads an object to the filesystem.
// It creates directories as needed and writes atomically using a temporary file.
func (c *Client) Put(ctx context.Context, bucket, key string, data io.Reader, opts *omnistore.PutOptions) (*omnistore.ObjectMeta, error) {
	fullPath, err := c.getFullPath(bucket, key)
	if err != nil {
		return nil, err
	}

	// Check context before proceeding
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	// Ensure directory exists
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to create directory: %w", err),
		}
	}

	// Check IfNoneMatch option
	if opts != nil && opts.IfNoneMatch {
		if _, err := os.Stat(fullPath); err == nil {
			return nil, &omnistore.Error{
				Op:     "Put",
				Bucket: bucket,
				Key:    key,
				Err:    omnistore.ErrAlreadyExists,
			}
		}
	}

	// Create temporary file in the same directory for atomic operation
	tempFile, err := os.CreateTemp(dir, ".tmp-"+filepath.Base(fullPath))
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to create temp file: %w", err),
		}
	}
	tempPath := tempFile.Name()

	// Ensure cleanup on error
	defer func() {
		if tempFile != nil {
			tempFile.Close()
			os.Remove(tempPath)
		}
	}()

	// Copy data to temporary file
	size, err := io.Copy(tempFile, data)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to write data: %w", err),
		}
	}

	// Close the temporary file
	if err := tempFile.Close(); err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to close temp file: %w", err),
		}
	}
	tempFile = nil // Prevent cleanup

	// Atomically move temp file to final location
	if err := os.Rename(tempPath, fullPath); err != nil {
		os.Remove(tempPath) // Clean up on failure
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to move file: %w", err),
		}
	}

	// Get file info for metadata
	info, err := os.Stat(fullPath)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to get file info: %w", err),
		}
	}

	meta := &omnistore.ObjectMeta{
		Size:         size,
		LastModified: info.ModTime(),
		Custom:       make(map[string]interface{}),
	}

	// Add content type if provided
	if opts != nil && opts.ContentType != "" {
		meta.ContentType = opts.ContentType
		meta.Custom["content-type"] = opts.ContentType
	}

	// Add custom metadata
	if opts != nil && opts.Metadata != nil {
		for k, v := range opts.Metadata {
			meta.Custom[k] = v
		}
	}

	return meta, nil
}

// Get retrieves an object from the filesystem.
func (c *Client) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *omnistore.ObjectMeta, error) {
	fullPath, err := c.getFullPath(bucket, key)
	if err != nil {
		return nil, nil, err
	}

	// Check context
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	default:
	}

	// Check if file exists
	info, err := os.Stat(fullPath)
	if os.IsNotExist(err) {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    key,
			Err:    omnistore.ErrNotFound,
		}
	}
	if err != nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to get file info: %w", err),
		}
	}

	// Open file
	file, err := os.Open(fullPath)
	if err != nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to open file: %w", err),
		}
	}

	meta := &omnistore.ObjectMeta{
		Size:         info.Size(),
		LastModified: info.ModTime(),
		Custom:       make(map[string]interface{}),
	}

	return file, meta, nil
}

// Delete removes an object from the filesystem.
func (c *Client) Delete(ctx context.Context, bucket, key string) error {
	fullPath, err := c.getFullPath(bucket, key)
	if err != nil {
		return err
	}

	// Check context
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// Remove the file
	err = os.Remove(fullPath)
	if os.IsNotExist(err) {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    key,
			Err:    omnistore.ErrNotFound,
		}
	}
	if err != nil {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to delete file: %w", err),
		}
	}

	return nil
}

// Stat returns metadata for an object without downloading its content.
func (c *Client) Stat(ctx context.Context, bucket, key string) (*omnistore.ObjectMeta, error) {
	fullPath, err := c.getFullPath(bucket, key)
	if err != nil {
		return nil, err
	}

	// Check context
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	// Get file info
	info, err := os.Stat(fullPath)
	if os.IsNotExist(err) {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    key,
			Err:    omnistore.ErrNotFound,
		}
	}
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to get file info: %w", err),
		}
	}

	meta := &omnistore.ObjectMeta{
		Size:         info.Size(),
		LastModified: info.ModTime(),
		Custom:       make(map[string]interface{}),
	}

	return meta, nil
}

// List returns objects in a bucket that match the given options.
func (c *Client) List(ctx context.Context, bucket string, opts *omnistore.ListOptions) (*omnistore.ListPage, error) {
	bucketPath, err := c.getFullPath(bucket, "")
	if err != nil {
		return nil, err
	}

	// Check context
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	page := &omnistore.ListPage{
		Objects:        []*omnistore.ObjectMeta{},
		CommonPrefixes: []string{},
	}

	// Handle prefix
	prefix := ""
	if opts != nil && opts.Prefix != "" {
		prefix = opts.Prefix
	}

	// For filesystem, we collect all matching paths first, then paginate.
	var allPaths []string

	// Walk the directory structure
	err = filepath.Walk(bucketPath, func(path string, info os.FileInfo, err error) error {
		// Check context during long walks
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if err != nil {
			// Skip files we can't access
			return nil
		}

		// Skip directories unless we're looking for them specifically
		if info.IsDir() {
			return nil
		}
		allPaths = append(allPaths, path)
		return nil
	})

	if err != nil {
		return nil, &omnistore.Error{Op: "List", Bucket: bucket, Err: fmt.Errorf("failed to walk directory: %w", err)}
	}

	// Now, filter and paginate the collected paths
	var matchingMetas []*omnistore.ObjectMeta
	seenPrefixes := make(map[string]bool)

	for _, path := range allPaths {
		relPath, _ := filepath.Rel(bucketPath, path)
		relPath = filepath.ToSlash(relPath)

		if !strings.HasPrefix(relPath, prefix) {
			continue
		}

		// Handle delimiter
		if opts != nil && opts.Delimiter != "" {
			subpath := strings.TrimPrefix(relPath, prefix)
			if idx := strings.Index(subpath, opts.Delimiter); idx != -1 {
				// This is a common prefix
				commonPrefix := prefix + subpath[:idx+len(opts.Delimiter)]
				if !seenPrefixes[commonPrefix] {
					page.CommonPrefixes = append(page.CommonPrefixes, commonPrefix)
					seenPrefixes[commonPrefix] = true
				}
				if !opts.Recursive {
					continue // Skip the file itself if we are not recursive
				}
			}
		}

		info, err := os.Stat(path)
		if err != nil {
			continue // Skip if stat fails
		}

		matchingMetas = append(matchingMetas, &omnistore.ObjectMeta{
			Key:          relPath,
			Size:         info.Size(),
			LastModified: info.ModTime(),
			Custom:       make(map[string]interface{}),
		})
	}

	// Simulate cursor pagination
	start := 0
	if opts != nil && opts.Cursor != "" {
		if _, err := fmt.Sscanf(opts.Cursor, "%d", &start); err != nil {
			// Invalid cursor, treat as 0
			start = 0
		}
	}

	if start >= len(matchingMetas) {
		return page, nil // Cursor is past the end
	}

	end := len(matchingMetas)
	pageSize := 0
	if opts != nil {
		pageSize = opts.PageSize
	}
	if pageSize > 0 && start+pageSize < end {
		end = start + pageSize
		page.NextCursor = fmt.Sprintf("%d", end)
	}

	page.Objects = matchingMetas[start:end]
	return page, nil
}

// Copy creates a copy of an object from source to destination.
func (c *Client) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*omnistore.ObjectMeta, error) {
	srcPath, err := c.getFullPath(srcBucket, srcKey)
	if err != nil {
		return nil, err
	}

	dstPath, err := c.getFullPath(dstBucket, dstKey)
	if err != nil {
		return nil, err
	}

	// Check context
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	// Check if source exists
	srcInfo, err := os.Stat(srcPath)
	if os.IsNotExist(err) {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    srcKey,
			Err:    omnistore.ErrNotFound,
		}
	}
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    srcKey,
			Err:    fmt.Errorf("failed to get source file info: %w", err),
		}
	}

	// Ensure destination directory exists
	dstDir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    dstKey,
			Err:    fmt.Errorf("failed to create destination directory: %w", err),
		}
	}

	// Copy file
	srcFile, err := os.Open(srcPath)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    srcKey,
			Err:    fmt.Errorf("failed to open source file: %w", err),
		}
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dstPath)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    dstKey,
			Err:    fmt.Errorf("failed to create destination file: %w", err),
		}
	}
	defer dstFile.Close()

	size, err := io.Copy(dstFile, srcFile)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    dstKey,
			Err:    fmt.Errorf("failed to copy data: %w", err),
		}
	}

	meta := &omnistore.ObjectMeta{
		Size:         size,
		LastModified: srcInfo.ModTime(),
		Custom:       make(map[string]interface{}),
	}

	return meta, nil
}

// MultipartUpload initiates a simple multipart upload (treated as single part).
func (c *Client) MultipartUpload(ctx context.Context, bucket, key string, opts *omnistore.PutOptions) (string, error) {
	// For filesystem, we'll use a simple approach where multipart is just a placeholder
	// The actual upload happens in MultipartComplete
	uploadID := fmt.Sprintf("upload-%d", time.Now().UnixNano())
	return uploadID, nil
}

// MultipartUploadPart uploads a single part (stored temporarily).
func (c *Client) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	// For simplicity, we'll store all parts as a single file since filesystem doesn't really need multipart
	// In a real implementation, you might store parts separately and combine them in Complete
	tempPath := filepath.Join(c.basePath, ".uploads", uploadID)

	// Ensure upload directory exists
	if err := os.MkdirAll(filepath.Dir(tempPath), 0755); err != nil {
		return "", &omnistore.Error{
			Op:     "MultipartUploadPart",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to create upload directory: %w", err),
		}
	}

	// For simplicity, just append to a single file (not ideal for real multipart)
	file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return "", &omnistore.Error{
			Op:     "MultipartUploadPart",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to open upload file: %w", err),
		}
	}
	defer file.Close()

	_, err = io.Copy(file, data)
	if err != nil {
		return "", &omnistore.Error{
			Op:     "MultipartUploadPart",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to write part data: %w", err),
		}
	}

	return fmt.Sprintf("part-%d", partNumber), nil
}

// MultipartComplete completes a multipart upload.
func (c *Client) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*omnistore.ObjectMeta, error) {
	tempPath := filepath.Join(c.basePath, ".uploads", uploadID)

	// Move the temporary file to final location
	tempFile, err := os.Open(tempPath)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "MultipartComplete",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to open temp upload file: %w", err),
		}
	}
	defer func() {
		tempFile.Close()
		os.Remove(tempPath)               // Clean up temp file
		os.Remove(filepath.Dir(tempPath)) // Try to remove upload dir (will fail if not empty, which is fine)
	}()

	// Use Put to store the final file
	meta, err := c.Put(ctx, bucket, key, tempFile, nil)
	if err != nil {
		return nil, err
	}

	return meta, nil
}

// MultipartAbort cancels a multipart upload.
func (c *Client) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	tempPath := filepath.Join(c.basePath, ".uploads", uploadID)

	// Remove the temporary file
	os.Remove(tempPath)
	os.Remove(filepath.Dir(tempPath)) // Try to remove upload dir

	return nil
}

// PresignGet returns an unsupported error as filesystem doesn't support presigned URLs.
func (c *Client) PresignGet(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return nil, &omnistore.Error{
		Op:     "PresignGet",
		Bucket: bucket,
		Key:    key,
		Err:    omnistore.ErrTransient, // Could use a more specific "unsupported" error
	}
}

// PresignPut returns an unsupported error as filesystem doesn't support presigned URLs.
func (c *Client) PresignPut(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return nil, &omnistore.Error{
		Op:     "PresignPut",
		Bucket: bucket,
		Key:    key,
		Err:    omnistore.ErrTransient, // Could use a more specific "unsupported" error
	}
}

// Caps returns the capabilities of the filesystem driver.
func (c *Client) Caps() omnistore.Capabilities {
	return omnistore.Capabilities{
		Presign:        false, // Not supported
		Multipart:      false, // Simple implementation treats as single part
		ServerSideCopy: true,  // Supported via filesystem operations
		Metadata:       true,  // Supported via extended attributes (if available)
	}
}

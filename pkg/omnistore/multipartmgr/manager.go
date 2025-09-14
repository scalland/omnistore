// Package multipartmgr provides background multipart upload management
// with concurrency, retries, and progress callbacks for large object uploads.
package multipartmgr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// ProgressFn receives progress updates during multipart uploads.
type ProgressFn func(transferred, total int64)

// Part represents a single part of a multipart upload.
type Part struct {
	Number   int
	Data     []byte
	ETag     string
	Size     int64
	Uploaded bool
}

// Config configures the multipart manager behavior.
type Config struct {
	// PartSize is the size of each part in bytes (default: 5MB)
	PartSize int64

	// Concurrency is the number of parts to upload concurrently (default: 4)
	Concurrency int

	// RetryCount is the number of retries per part (default: 3)
	RetryCount int

	// RetryDelay is the base delay between retries (default: 1s)
	RetryDelay time.Duration

	// Progress callback for upload progress
	Progress ProgressFn
}

// DefaultConfig returns a sensible default configuration.
func DefaultConfig() *Config {
	return &Config{
		PartSize:    5 * 1024 * 1024, // 5MB
		Concurrency: 4,
		RetryCount:  3,
		RetryDelay:  1 * time.Second,
	}
}

// PartUploader defines the interface for uploading individual parts.
// Drivers that support multipart uploads should implement this.
type PartUploader interface {
	// InitiateMultipartUpload starts a new multipart upload session
	InitiateMultipartUpload(ctx context.Context, bucket, key string) (uploadID string, err error)

	// UploadPart uploads a single part
	UploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data []byte) (etag string, err error)

	// CompleteMultipartUpload finalizes the multipart upload
	CompleteMultipartUpload(ctx context.Context, bucket, key, uploadID string, parts []Part) error

	// AbortMultipartUpload cancels the multipart upload
	AbortMultipartUpload(ctx context.Context, bucket, key, uploadID string) error
}

// Manager coordinates multipart uploads with concurrency and retries.
type Manager struct {
	config *Config
}

// New creates a new multipart manager with the given configuration.
func New(config *Config) *Manager {
	if config == nil {
		config = DefaultConfig()
	}

	// Apply defaults for zero values
	if config.PartSize <= 0 {
		config.PartSize = 5 * 1024 * 1024
	}
	if config.Concurrency <= 0 {
		config.Concurrency = 4
	}
	if config.RetryCount < 0 {
		config.RetryCount = 3
	}
	if config.RetryDelay <= 0 {
		config.RetryDelay = 1 * time.Second
	}

	return &Manager{
		config: config,
	}
}

// Upload performs a multipart upload using the given uploader.
func (m *Manager) Upload(ctx context.Context, uploader PartUploader, bucket, key string, data io.Reader) error {
	// Read all data into memory first
	// In a production implementation, this could be optimized to stream
	allData, err := io.ReadAll(data)
	if err != nil {
		return fmt.Errorf("failed to read data: %w", err)
	}

	totalSize := int64(len(allData))

	// If the data is smaller than one part, don't use multipart
	if totalSize <= m.config.PartSize {
		return errors.New("data too small for multipart upload")
	}

	// Initiate multipart upload
	uploadID, err := uploader.InitiateMultipartUpload(ctx, bucket, key)
	if err != nil {
		return fmt.Errorf("failed to initiate multipart upload: %w", err)
	}

	// Split data into parts
	parts := m.splitIntoParts(allData)

	// Upload parts concurrently
	err = m.uploadParts(ctx, uploader, bucket, key, uploadID, parts, totalSize)
	if err != nil {
		// Attempt to abort the upload on failure
		_ = uploader.AbortMultipartUpload(ctx, bucket, key, uploadID)
		return err
	}

	// Complete the multipart upload
	err = uploader.CompleteMultipartUpload(ctx, bucket, key, uploadID, parts)
	if err != nil {
		return fmt.Errorf("failed to complete multipart upload: %w", err)
	}

	return nil
}

// splitIntoParts divides the data into appropriately sized parts.
func (m *Manager) splitIntoParts(data []byte) []Part {
	var parts []Part
	partNumber := 1
	offset := 0

	for offset < len(data) {
		end := offset + int(m.config.PartSize)
		if end > len(data) {
			end = len(data)
		}

		partData := make([]byte, end-offset)
		copy(partData, data[offset:end])

		parts = append(parts, Part{
			Number: partNumber,
			Data:   partData,
			Size:   int64(len(partData)),
		})

		partNumber++
		offset = end
	}

	return parts
}

// uploadParts uploads all parts concurrently with retries.
func (m *Manager) uploadParts(ctx context.Context, uploader PartUploader, bucket, key, uploadID string, parts []Part, totalSize int64) error {
	// Use a semaphore to limit concurrency
	sem := make(chan struct{}, m.config.Concurrency)

	var wg sync.WaitGroup
	var uploadErrors []error
	var errorMux sync.Mutex

	var totalTransferred int64

	for i := range parts {
		wg.Add(1)

		go func(partIndex int) {
			defer wg.Done()

			// Acquire semaphore
			sem <- struct{}{}
			defer func() { <-sem }()

			part := &parts[partIndex]

			// Retry logic
			var lastErr error
			for attempt := 0; attempt <= m.config.RetryCount; attempt++ {
				select {
				case <-ctx.Done():
					errorMux.Lock()
					uploadErrors = append(uploadErrors, ctx.Err())
					errorMux.Unlock()
					return
				default:
				}

				etag, err := uploader.UploadPart(ctx, bucket, key, uploadID, part.Number, part.Data)
				if err == nil {
					part.ETag = etag
					part.Uploaded = true

					// Update progress
					transferred := atomic.AddInt64(&totalTransferred, part.Size)
					if m.config.Progress != nil {
						m.config.Progress(transferred, totalSize)
					}

					return
				}

				lastErr = err

				// Wait before retry (exponential backoff)
				if attempt < m.config.RetryCount {
					delay := m.config.RetryDelay * time.Duration(1<<attempt)
					time.Sleep(delay)
				}
			}

			// All retries failed
			errorMux.Lock()
			uploadErrors = append(uploadErrors, fmt.Errorf("part %d failed after %d attempts: %w", part.Number, m.config.RetryCount+1, lastErr))
			errorMux.Unlock()
		}(i)
	}

	wg.Wait()

	if len(uploadErrors) > 0 {
		return fmt.Errorf("multipart upload failed with %d errors: %v", len(uploadErrors), uploadErrors[0])
	}

	// Verify all parts were uploaded
	for _, part := range parts {
		if !part.Uploaded {
			return fmt.Errorf("part %d was not uploaded", part.Number)
		}
	}

	return nil
}

// EstimatePartCount calculates how many parts will be created for a given size.
func (m *Manager) EstimatePartCount(size int64) int {
	if size <= m.config.PartSize {
		return 1
	}
	return int((size + m.config.PartSize - 1) / m.config.PartSize)
}

// MinSizeForMultipart returns the minimum size that benefits from multipart upload.
func (m *Manager) MinSizeForMultipart() int64 {
	return m.config.PartSize + 1
}

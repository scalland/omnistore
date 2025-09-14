// Package omnistore provides a unified interface for object storage operations
// across different cloud providers and storage backends.
package omnistore

import (
	"context"
	"io"
	"net/url"
	"time"
)

// Client provides a unified interface for object storage operations.
// Implementations should handle provider-specific authentication and configuration.
type Client interface {
	// Put uploads an object to the specified bucket and key.
	// The data is read from the provided io.Reader until EOF.
	// Options can be used to set metadata, content type, and other upload parameters.
	Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error)

	// Get retrieves an object from the specified bucket and key.
	// Returns a ReadCloser for the object data, metadata, and any error.
	// The caller is responsible for closing the returned ReadCloser.
	Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error)

	// Delete removes an object from the specified bucket and key. Returns an error
	// if the object doesn't exist or cannot be deleted. A compliant driver
	// should return ErrNotFound if the object does not exist.
	Delete(ctx context.Context, bucket, key string) error

	// Stat returns metadata for an object without downloading its content.
	// Useful for checking if an object exists and getting its properties.
	Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error)

	// List returns objects in a bucket that match the given options.
	// The returned ListPage contains the objects for the current page and a
	// cursor for retrieving the next page.
	List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error)

	// Copy creates a copy of an object from source to destination.
	// Both source and destination are specified as bucket/key pairs.
	Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error)

	// MultipartUpload initiates a multipart upload for large objects.
	// Returns an upload ID that can be used with subsequent multipart operations.
	MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error)

	// MultipartUploadPart uploads a single part in a multipart upload.
	// The uploadID must be obtained from MultipartUpload.
	// Parts are numbered starting from 1 and can be uploaded in parallel.
	MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error)

	// MultipartComplete completes a multipart upload by combining all uploaded parts.
	// The parts slice should contain the ETag returned from each MultipartUploadPart call.
	MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error)

	// MultipartAbort cancels a multipart upload and removes any uploaded parts.
	// This should be called if a multipart upload needs to be cancelled.
	MultipartAbort(ctx context.Context, bucket, key, uploadID string) error

	// PresignGet generates a pre-signed URL for downloading an object.
	// The URL allows temporary access without requiring authentication.
	PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error)

	// PresignPut generates a pre-signed URL for uploading an object.
	// The URL allows temporary upload access without requiring authentication.
	PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error)

	// Caps returns the capabilities of the storage client.
	// This allows callers to check for supported features like presigning or multipart uploads.
	Caps() Capabilities
}

// Capabilities describes the features supported by a driver.
type Capabilities struct {
	// Presign indicates if the driver supports generating pre-signed URLs.
	Presign bool
	// Multipart indicates if the driver supports multipart uploads.
	Multipart bool
	// ServerSideCopy indicates if the driver supports efficient server-side copying.
	ServerSideCopy bool
	// Metadata indicates if the driver supports storing custom key-value metadata with objects.
	Metadata bool
}

// ObjectMeta contains metadata information about an object.
type ObjectMeta struct {
	// Key is the unique identifier for the object within a bucket.
	Key string `json:"key"`

	// Size is the size of the object in bytes.
	Size int64 `json:"size"`

	// ETag is the entity tag (hash) of the object, often used for caching and versioning.
	ETag string `json:"etag"`

	// ContentType is the MIME type of the object content.
	ContentType string `json:"content_type"`

	// Checksum is a hash of the object content, used for integrity verification.
	Checksum string `json:"checksum"`

	// LastModified is the timestamp when the object was last modified.
	LastModified time.Time `json:"last_modified"`

	// Custom contains provider-specific or user-defined metadata key-value pairs.
	Custom map[string]interface{} `json:"custom,omitempty"`
}

// ListPage represents a single page of results from a List operation.
type ListPage struct {
	// Objects is the slice of object metadata for the current page.
	Objects []*ObjectMeta

	// NextCursor is an opaque token for retrieving the next page.
	// An empty NextCursor indicates that there are no more results.
	NextCursor string

	// CommonPrefixes contains prefixes (simulated directories) returned by a delimited list operation.
	CommonPrefixes []string
}

// ProgressFn is a callback function for reporting upload/download progress.
// It receives the number of bytes transferred so far.
type ProgressFn func(transferred int64)

// PutOptions specifies options for uploading objects.
type PutOptions struct {
	// ContentType sets the MIME type of the object.
	// If not specified, it may be inferred from the object key or content.
	ContentType string

	// Metadata contains custom key-value pairs to store with the object.
	// These are typically stored as HTTP headers or provider-specific metadata.
	Metadata map[string]string

	// Checksum is a hash of the content used for integrity verification during upload.
	// The format depends on the provider (e.g., MD5, SHA256).
	Checksum string

	// IfNoneMatch prevents overwriting an existing object when set to true.
	// The upload will fail if an object with the same key already exists.
	IfNoneMatch bool

	// Progress is an optional callback function that receives periodic updates
	// about the upload progress. It's called with the number of bytes transferred.
	Progress ProgressFn
}

// PresignOptions specifies options for generating pre-signed URLs.
type PresignOptions struct {
	// Method is the HTTP method the pre-signed URL will support (GET, PUT, POST, etc.).
	// Default is GET for download URLs and PUT for upload URLs.
	Method string

	// Expiry is how long the pre-signed URL remains valid.
	// After this duration, the URL will no longer work.
	Expiry time.Duration

	// ContentType specifies the expected content type for upload URLs.
	// This may be enforced by the storage provider.
	ContentType string

	// Headers contains additional HTTP headers that must be included in requests using the URL.
	// These headers will be validated by the storage provider.
	Headers map[string]string
}

// ListOptions specifies options for listing objects in a bucket.
type ListOptions struct {
	// Prefix filters objects to only those whose keys start with this string.
	// Use empty string to list all objects.
	Prefix string

	// Delimiter is used to group objects by a common prefix.
	// Commonly set to "/" to simulate directory-like listing.
	Delimiter string

	// Recursive determines whether to list objects recursively.
	// When false and Delimiter is set, only immediate "subdirectories" are listed.
	Recursive bool

	// PageSize limits the number of objects returned in a single response.
	// Use for pagination when dealing with buckets containing many objects.
	PageSize int

	// Cursor is an opaque token used to retrieve the next page of results.
	// It should be the NextCursor from a previous ListPage response.
	Cursor string
}

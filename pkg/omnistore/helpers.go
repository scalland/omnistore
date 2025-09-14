package omnistore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
)

// PutBytes is a convenience helper that uploads a byte slice to the given bucket and key.
func PutBytes(ctx context.Context, c Client, bucket, key string, data []byte, opts *PutOptions) (*ObjectMeta, error) {
	r := bytes.NewReader(data)
	meta, err := c.Put(ctx, bucket, key, r, opts)
	if err != nil {
		return nil, err
	}
	return meta, nil
}

// GetBytes is a convenience helper that downloads an object and returns its content as a byte slice.
func GetBytes(ctx context.Context, c Client, bucket, key string) ([]byte, *ObjectMeta, error) {
	rc, meta, err := c.Get(ctx, bucket, key)
	if err != nil {
		return nil, nil, err
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, meta, &Error{
			Op:     "GetBytes (ReadAll)",
			Bucket: bucket,
			Key:    key,
			Err:    err,
		}
	}
	return data, meta, nil
}

// PutFile is a convenience helper that uploads a local file to the given bucket and key.
func PutFile(ctx context.Context, c Client, bucket, key, path string, opts *PutOptions) (*ObjectMeta, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, &Error{
			Op:     "PutFile (Open)",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to open source file %q: %w", path, err),
		}
	}
	defer f.Close()

	return c.Put(ctx, bucket, key, f, opts)
}

// GetFile is a convenience helper that downloads an object and saves it to a local file.
func GetFile(ctx context.Context, c Client, bucket, key, outPath string) (*ObjectMeta, error) {
	rc, meta, err := c.Get(ctx, bucket, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	f, err := os.Create(outPath)
	if err != nil {
		return meta, &Error{
			Op:     "GetFile (Create)",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to create destination file %q: %w", outPath, err),
		}
	}
	defer f.Close()

	if _, err := io.Copy(f, rc); err != nil {
		return meta, &Error{
			Op:     "GetFile (Copy)",
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("failed to write to destination file %q: %w", outPath, err),
		}
	}

	return meta, nil
}

// CopyBetweenClients copies an object from a source client/bucket/key to a
// destination client/bucket/key. It streams the object data, making it suitable
// for copying between different storage backends.
// Note that metadata like ContentType from the source object is not automatically
// propagated. If needed, you can perform a Stat on the source, and pass the
// relevant details in PutOptions to the destination.
func CopyBetweenClients(ctx context.Context, srcClient Client, srcBucket, srcKey string, dstClient Client, dstBucket, dstKey string, opts *PutOptions) (*ObjectMeta, error) {
	// Get the object from the source
	rc, _, err := srcClient.Get(ctx, srcBucket, srcKey)
	if err != nil {
		return nil, &Error{
			Op:     "CopyBetweenClients (Get)",
			Bucket: srcBucket,
			Key:    srcKey,
			Err:    fmt.Errorf("failed to get source object: %w", err),
		}
	}
	defer rc.Close()

	// Put the object to the destination
	// The call to Put will wrap any errors that occur.
	return dstClient.Put(ctx, dstBucket, dstKey, rc, opts)
}

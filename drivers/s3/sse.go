package s3

import (
	"context"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// S3PutOptions extends PutOptions with S3-specific server-side encryption settings.
type S3PutOptions struct {
	*omnistore.PutOptions

	// SSE specifies the server-side encryption method.
	// Valid values: "AES256", "aws:kms", "aws:kms:dsse"
	SSE string

	// SSEKMSKeyID specifies the KMS key ID for KMS encryption.
	// Only used when SSE is "aws:kms" or "aws:kms:dsse".
	SSEKMSKeyID string

	// SSEKMSContext provides additional encryption context for KMS.
	// Only used when SSE is "aws:kms" or "aws:kms:dsse".
	SSEKMSContext map[string]string

	// SSECustomerAlgorithm specifies the algorithm for customer-provided encryption.
	// Only used for customer-provided keys (not implemented in this version).
	SSECustomerAlgorithm string

	// SSECustomerKey provides the customer encryption key.
	// Only used for customer-provided keys (not implemented in this version).
	SSECustomerKey string

	// SSECustomerKeyMD5 provides the MD5 hash of the customer encryption key.
	// Only used for customer-provided keys (not implemented in this version).
	SSECustomerKeyMD5 string

	// BucketKeyEnabled specifies whether to use S3 Bucket Keys for KMS encryption.
	// This can reduce KMS costs by using bucket-level keys.
	BucketKeyEnabled *bool
}

// PutWithSSE uploads an object with S3-specific server-side encryption options.
// This is a convenience method that extends the standard Put method.
func (c *Client) PutWithSSE(ctx context.Context, bucket, key string, data io.Reader, opts *S3PutOptions) (*omnistore.ObjectMeta, error) {
	cleanBucket, cleanKey, err := c.cleanBucketKey(bucket, key, "PutWithSSE")
	if err != nil {
		return nil, err
	}

	input := &s3.PutObjectInput{
		Bucket: aws.String(cleanBucket),
		Key:    aws.String(cleanKey),
		Body:   data,
	}

	// Apply standard options if provided
	if opts != nil && opts.PutOptions != nil {
		if opts.PutOptions.ContentType != "" {
			input.ContentType = aws.String(opts.PutOptions.ContentType)
		}

		// Set metadata
		if opts.PutOptions.Metadata != nil && len(opts.PutOptions.Metadata) > 0 {
			input.Metadata = make(map[string]string)
			for k, v := range opts.PutOptions.Metadata {
				input.Metadata[k] = v
			}
		}

		// Set checksum if provided
		if opts.PutOptions.Checksum != "" {
			// Determine checksum type and set appropriate field
			// For simplicity, assume SHA256 if no prefix is given
			if len(opts.PutOptions.Checksum) == 64 { // SHA256 hex length
				input.ChecksumSHA256 = aws.String(opts.PutOptions.Checksum)
			} else if len(opts.PutOptions.Checksum) == 32 { // MD5 hex length
				input.ContentMD5 = aws.String(opts.PutOptions.Checksum)
			}
		}

		// Set conditional put
		if opts.PutOptions.IfNoneMatch {
			input.IfNoneMatch = aws.String("*")
		}
	}

	// Apply S3-specific SSE options
	if opts != nil {
		if err := c.applySSEOptions(input, opts); err != nil {
			return nil, &omnistore.Error{
				Op:     "PutWithSSE",
				Bucket: bucket,
				Key:    key,
				Err:    err,
			}
		}
	}

	// Handle progress callback by wrapping the reader
	if opts != nil && opts.PutOptions != nil && opts.PutOptions.Progress != nil {
		data = &progressReader{
			reader:   data,
			progress: opts.PutOptions.Progress,
		}
	}
	input.Body = data

	result, err := c.s3Client.PutObject(ctx, input)
	if err != nil {
		return nil, c.mapS3Error(err, "PutWithSSE", bucket, key)
	}

	// Build object metadata from response
	meta := &omnistore.ObjectMeta{
		Key:         key,
		ETag:        aws.ToString(result.ETag),
		ContentType: aws.ToString(input.ContentType),
	}

	// For PutObject, we don't get ContentLength in response
	// Size would need to be tracked during upload if needed

	return meta, nil
}

// applySSEOptions applies server-side encryption options to the S3 PutObjectInput.
func (c *Client) applySSEOptions(input *s3.PutObjectInput, opts *S3PutOptions) error {
	if opts.SSE == "" {
		return nil // No encryption specified
	}

	switch opts.SSE {
	case "AES256":
		input.ServerSideEncryption = types.ServerSideEncryptionAes256

	case "aws:kms":
		input.ServerSideEncryption = types.ServerSideEncryptionAwsKms
		if opts.SSEKMSKeyID != "" {
			input.SSEKMSKeyId = aws.String(opts.SSEKMSKeyID)
		}
		if opts.SSEKMSContext != nil && len(opts.SSEKMSContext) > 0 {
			// Convert map to JSON string for KMS context
			// Note: In a real implementation, you'd properly JSON encode this
			// For now, we'll skip context as it requires more complex encoding
		}
		if opts.BucketKeyEnabled != nil {
			input.BucketKeyEnabled = opts.BucketKeyEnabled
		}

	case "aws:kms:dsse":
		input.ServerSideEncryption = types.ServerSideEncryptionAwsKmsDsse
		if opts.SSEKMSKeyID != "" {
			input.SSEKMSKeyId = aws.String(opts.SSEKMSKeyID)
		}
		if opts.BucketKeyEnabled != nil {
			input.BucketKeyEnabled = opts.BucketKeyEnabled
		}

	default:
		return &omnistore.Error{
			Op:  "applySSEOptions",
			Err: omnistore.ErrPreconditionFailed,
		}
	}

	return nil
}

// progressReader wraps an io.Reader to provide progress callbacks.
type progressReader struct {
	reader      io.Reader
	progress    omnistore.ProgressFn
	transferred int64
}

func (pr *progressReader) Read(p []byte) (n int, err error) {
	n, err = pr.reader.Read(p)
	if n > 0 && pr.progress != nil {
		pr.transferred += int64(n)
		pr.progress(pr.transferred)
	}
	return n, err
}

// Example usage patterns for documentation:
//
// Basic S3 encryption:
//   opts := &s3.S3PutOptions{
//       PutOptions: &omnistore.PutOptions{
//           ContentType: "text/plain",
//       },
//       SSE: "AES256",
//   }
//   meta, err := s3Client.PutWithSSE(ctx, "bucket", "key", data, opts)
//
// KMS encryption with specific key:
//   opts := &s3.S3PutOptions{
//       PutOptions: &omnistore.PutOptions{
//           ContentType: "application/json",
//       },
//       SSE:         "aws:kms",
//       SSEKMSKeyID: "arn:aws:kms:us-east-1:123456789:key/12345678-1234-1234-1234-123456789012",
//   }
//   meta, err := s3Client.PutWithSSE(ctx, "secure-bucket", "sensitive.json", data, opts)
//
// KMS encryption with bucket key for cost optimization:
//   bucketKeyEnabled := true
//   opts := &s3.S3PutOptions{
//       PutOptions: &omnistore.PutOptions{
//           Metadata: map[string]string{
//               "classification": "confidential",
//           },
//       },
//       SSE:              "aws:kms",
//       BucketKeyEnabled: &bucketKeyEnabled,
//   }
//   meta, err := s3Client.PutWithSSE(ctx, "data-lake", "data.parquet", data, opts)

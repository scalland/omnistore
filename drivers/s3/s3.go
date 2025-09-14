// Package s3 provides an Amazon S3-compatible implementation of the omnistore Client interface.
package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/scalland/omnistore/pkg/omnistore"
)

func init() {
	omnistore.Register(&Driver{})
}

// Driver implements the omnistore.Driver interface for S3-compatible storage.
type Driver struct{}

// Name returns the name of the S3 driver.
func (d *Driver) Name() string {
	return "s3"
}

// Open creates a new S3 client with the given configuration.
func (d *Driver) Open(ctx context.Context, cfg interface{}) (omnistore.Client, error) {
	s3Config, ok := cfg.(*Config)
	if !ok {
		// Try to convert from map if it's a parsed DSN
		if cfgMap, ok := cfg.(map[string]string); ok {
			s3Config = &Config{}
			s3Config.Region = cfgMap["region"]
			s3Config.Bucket = cfgMap["bucket"]
			s3Config.AccessKeyID = cfgMap["access_key"]
			s3Config.SecretAccessKey = cfgMap["secret_key"]
			s3Config.SessionToken = cfgMap["session_token"]
			s3Config.Endpoint = cfgMap["endpoint"]
			if pathStyle, exists := cfgMap["force_path_style"]; exists {
				s3Config.ForcePathStyle = pathStyle == "true"
			}
			if skipVerify, exists := cfgMap["tls_insecure_skip_verify"]; exists {
				s3Config.TLSInsecureSkipVerify = skipVerify == "true"
			}
		} else {
			return nil, &omnistore.Error{
				Op:  "Open",
				Err: fmt.Errorf("S3 driver expects *Config or map[string]string, got %T", cfg),
			}
		}
	}

	if s3Config.Region == "" {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("S3 driver requires region"),
		}
	}

	if s3Config.Bucket == "" {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("S3 driver requires bucket"),
		}
	}

	// Build AWS configuration
	var awsConfig aws.Config
	var err error

	if s3Config.AccessKeyID != "" && s3Config.SecretAccessKey != "" {
		// Use provided credentials
		creds := credentials.NewStaticCredentialsProvider(
			s3Config.AccessKeyID,
			s3Config.SecretAccessKey,
			s3Config.SessionToken,
		)
		awsConfig, err = config.LoadDefaultConfig(ctx,
			config.WithRegion(s3Config.Region),
			config.WithCredentialsProvider(creds),
		)
	} else {
		// Use default credential chain (IAM, env vars, etc.)
		awsConfig, err = config.LoadDefaultConfig(ctx,
			config.WithRegion(s3Config.Region),
		)
	}

	if err != nil {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("failed to load AWS config: %w", err),
		}
	}

	// Create S3 service client
	var s3Client *s3.Client

	if s3Config.Endpoint != "" {
		// Custom endpoint (e.g., MinIO)
		s3Client = s3.NewFromConfig(awsConfig, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(s3Config.Endpoint)
			o.UsePathStyle = s3Config.ForcePathStyle
		})
	} else {
		// Standard S3
		s3Client = s3.NewFromConfig(awsConfig, func(o *s3.Options) {
			o.UsePathStyle = s3Config.ForcePathStyle
		})
	}

	// Create uploader and downloader
	uploader := manager.NewUploader(s3Client)
	downloader := manager.NewDownloader(s3Client)

	return &Client{
		s3Client:   s3Client,
		uploader:   uploader,
		downloader: downloader,
		bucket:     s3Config.Bucket,
		region:     s3Config.Region,
		config:     s3Config,
	}, nil
}

// Config contains configuration for the S3 driver.
type Config struct {
	Region                string
	Bucket                string
	AccessKeyID           string
	SecretAccessKey       string
	SessionToken          string
	Endpoint              string // optional for MinIO/compat
	ForcePathStyle        bool
	TLSInsecureSkipVerify bool
	Common                omnistore.CommonConfig
}

// Client implements the omnistore.Client interface using S3.
type Client struct {
	s3Client   *s3.Client
	uploader   *manager.Uploader
	downloader *manager.Downloader
	bucket     string
	region     string
	config     *Config
}

// mapS3Error maps AWS S3 errors to omnistore sentinel errors.
func (c *Client) mapS3Error(err error, op, bucket, key string) error {
	if err == nil {
		return nil
	}

	// Handle AWS API errors
	var awsErr *types.NoSuchKey
	if errors.As(err, &awsErr) {
		return &omnistore.Error{
			Op:     op,
			Bucket: bucket,
			Key:    key,
			Err:    omnistore.ErrNotFound,
		}
	}

	var awsNoBucket *types.NoSuchBucket
	if errors.As(err, &awsNoBucket) {
		return &omnistore.Error{
			Op:     op,
			Bucket: bucket,
			Key:    key,
			Err:    omnistore.ErrNotFound,
		}
	}

	// Handle generic AWS errors
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound":
			return &omnistore.Error{
				Op:     op,
				Bucket: bucket,
				Key:    key,
				Err:    omnistore.ErrNotFound,
			}
		case "BucketAlreadyOwnedByYou", "BucketAlreadyExists":
			return &omnistore.Error{
				Op:     op,
				Bucket: bucket,
				Key:    key,
				Err:    omnistore.ErrAlreadyExists,
			}
		case "PreconditionFailed":
			return &omnistore.Error{
				Op:     op,
				Bucket: bucket,
				Key:    key,
				Err:    omnistore.ErrPreconditionFailed,
			}
		case "Forbidden", "AccessDenied":
			return &omnistore.Error{
				Op:     op,
				Bucket: bucket,
				Key:    key,
				Err:    omnistore.ErrForbidden,
			}
		case "Unauthorized":
			return &omnistore.Error{
				Op:     op,
				Bucket: bucket,
				Key:    key,
				Err:    omnistore.ErrUnauthorized,
			}
		case "QuotaExceeded", "ServiceUnavailable":
			return &omnistore.Error{
				Op:        op,
				Bucket:    bucket,
				Key:       key,
				Err:       omnistore.ErrTransient,
				Temporary: true,
			}
		}
	}

	// Return wrapped original error if no mapping found
	return &omnistore.Error{
		Op:     op,
		Bucket: bucket,
		Key:    key,
		Err:    err,
	}
}

// cleanBucketKey validates and cleans bucket and key names using omnistore.CleanKey.
func (c *Client) cleanBucketKey(bucket, key, op string) (string, string, error) {
	cleanBucket, err := omnistore.CleanKey(bucket)
	if err != nil {
		return "", "", &omnistore.Error{
			Op:     op,
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("invalid bucket name: %w", err),
		}
	}

	cleanKey, err := omnistore.CleanKey(key)
	if err != nil {
		return "", "", &omnistore.Error{
			Op:     op,
			Bucket: bucket,
			Key:    key,
			Err:    fmt.Errorf("invalid key: %w", err),
		}
	}

	return cleanBucket, cleanKey, nil
}

// Put uploads an object to S3.
func (c *Client) Put(ctx context.Context, bucket, key string, data io.Reader, opts *omnistore.PutOptions) (*omnistore.ObjectMeta, error) {
	cleanBucket, cleanKey, err := c.cleanBucketKey(bucket, key, "Put")
	if err != nil {
		return nil, err
	}
	input := &s3.PutObjectInput{
		Bucket: aws.String(cleanBucket),
		Key:    aws.String(cleanKey),
		Body:   data,
	}

	// Set content type
	if opts != nil && opts.ContentType != "" {
		input.ContentType = aws.String(opts.ContentType)
	}

	// Set metadata
	if opts != nil && opts.Metadata != nil && len(opts.Metadata) > 0 {
		input.Metadata = make(map[string]string)
		for k, v := range opts.Metadata {
			input.Metadata[k] = v
		}
	}

	// Set checksum if provided
	if opts != nil && opts.Checksum != "" {
		// Determine checksum type
		if len(opts.Checksum) == 32 {
			// MD5
			input.ContentMD5 = aws.String(opts.Checksum)
		} else if len(opts.Checksum) == 64 {
			// SHA256
			input.ChecksumSHA256 = aws.String(opts.Checksum)
		}
	}

	// Set conditional request
	if opts != nil && opts.IfNoneMatch {
		input.IfNoneMatch = aws.String("*")
	}

	result, err := c.s3Client.PutObject(ctx, input)
	if err != nil {
		return nil, c.mapS3Error(err, "Put", bucket, key)
	}

	meta := &omnistore.ObjectMeta{
		ETag:   strings.Trim(aws.ToString(result.ETag), "\""),
		Custom: make(map[string]interface{}),
	}

	if opts != nil && opts.ContentType != "" {
		meta.ContentType = opts.ContentType
	}

	return meta, nil
}

// Get retrieves an object from S3.
func (c *Client) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *omnistore.ObjectMeta, error) {
	cleanBucket, cleanKey, err := c.cleanBucketKey(bucket, key, "Get")
	if err != nil {
		return nil, nil, err
	}

	input := &s3.GetObjectInput{
		Bucket: aws.String(cleanBucket),
		Key:    aws.String(cleanKey),
	}

	result, err := c.s3Client.GetObject(ctx, input)
	if err != nil {
		return nil, nil, c.mapS3Error(err, "Get", bucket, key)
	}

	meta := &omnistore.ObjectMeta{
		Size:         aws.ToInt64(result.ContentLength),
		ETag:         strings.Trim(aws.ToString(result.ETag), "\""),
		ContentType:  aws.ToString(result.ContentType),
		LastModified: aws.ToTime(result.LastModified),
		Custom:       make(map[string]interface{}),
	}

	// Add metadata
	if result.Metadata != nil {
		for k, v := range result.Metadata {
			meta.Custom[k] = v
		}
	}

	return result.Body, meta, nil
}

// Delete removes an object from S3.
func (c *Client) Delete(ctx context.Context, bucket, key string) error {
	input := &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}

	_, err := c.s3Client.DeleteObject(ctx, input)
	if err != nil {
		return c.mapS3Error(err, "Delete", bucket, key)
	}

	return nil
}

// Stat returns metadata for an object using HeadObject.
func (c *Client) Stat(ctx context.Context, bucket, key string) (*omnistore.ObjectMeta, error) {
	input := &s3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}

	result, err := c.s3Client.HeadObject(ctx, input)
	if err != nil {
		return nil, c.mapS3Error(err, "Stat", bucket, key)
	}

	meta := &omnistore.ObjectMeta{
		Size:         aws.ToInt64(result.ContentLength),
		ETag:         strings.Trim(aws.ToString(result.ETag), "\""),
		ContentType:  aws.ToString(result.ContentType),
		LastModified: aws.ToTime(result.LastModified),
		Custom:       make(map[string]interface{}),
	}

	// Add metadata
	if result.Metadata != nil {
		for k, v := range result.Metadata {
			meta.Custom[k] = v
		}
	}

	return meta, nil
}

// List returns objects using ListObjectsV2.
func (c *Client) List(ctx context.Context, bucket string, opts *omnistore.ListOptions) (*omnistore.ListPage, error) {
	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
	}

	if opts != nil {
		if opts.Prefix != "" {
			input.Prefix = aws.String(opts.Prefix)
		}
		if opts.Delimiter != "" {
			input.Delimiter = aws.String(opts.Delimiter)
		}
		if opts.PageSize > 0 {
			input.MaxKeys = aws.Int32(int32(opts.PageSize))
		}
	}

	result, err := c.s3Client.ListObjectsV2(ctx, input)
	if err != nil {
		return nil, c.mapS3Error(err, "List", bucket, "")
	}

	var objects []*omnistore.ObjectMeta
	for _, obj := range result.Contents {
		meta := &omnistore.ObjectMeta{
			Size:         aws.ToInt64(obj.Size),
			ETag:         strings.Trim(aws.ToString(obj.ETag), "\""),
			LastModified: aws.ToTime(obj.LastModified),
			Custom:       map[string]interface{}{"key": aws.ToString(obj.Key)},
		}
		objects = append(objects, meta)
	}

	return &omnistore.ListPage{
		Objects:    objects,
		NextCursor: "", // S3 pagination could be implemented with ContinuationToken
	}, nil
}

// Copy creates a copy using CopyObject.
func (c *Client) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*omnistore.ObjectMeta, error) {
	copySource := fmt.Sprintf("%s/%s", srcBucket, srcKey)
	input := &s3.CopyObjectInput{
		Bucket:     aws.String(dstBucket),
		Key:        aws.String(dstKey),
		CopySource: aws.String(copySource),
	}

	result, err := c.s3Client.CopyObject(ctx, input)
	if err != nil {
		return nil, c.mapS3Error(err, "Copy", dstBucket, dstKey)
	}

	meta := &omnistore.ObjectMeta{
		ETag:         strings.Trim(aws.ToString(result.CopyObjectResult.ETag), "\""),
		LastModified: aws.ToTime(result.CopyObjectResult.LastModified),
		Custom:       make(map[string]interface{}),
	}

	return meta, nil
}

// MultipartUpload initiates a multipart upload.
func (c *Client) MultipartUpload(ctx context.Context, bucket, key string, opts *omnistore.PutOptions) (string, error) {
	input := &s3.CreateMultipartUploadInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}

	if opts != nil && opts.ContentType != "" {
		input.ContentType = aws.String(opts.ContentType)
	}

	if opts != nil && opts.Metadata != nil && len(opts.Metadata) > 0 {
		input.Metadata = make(map[string]string)
		for k, v := range opts.Metadata {
			input.Metadata[k] = v
		}
	}

	result, err := c.s3Client.CreateMultipartUpload(ctx, input)
	if err != nil {
		return "", c.mapS3Error(err, "MultipartUpload", bucket, key)
	}

	return aws.ToString(result.UploadId), nil
}

// MultipartUploadPart uploads a part.
func (c *Client) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	input := &s3.UploadPartInput{
		Bucket:     aws.String(bucket),
		Key:        aws.String(key),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(int32(partNumber)),
		Body:       data,
	}

	result, err := c.s3Client.UploadPart(ctx, input)
	if err != nil {
		return "", c.mapS3Error(err, "MultipartUploadPart", bucket, key)
	}

	return strings.Trim(aws.ToString(result.ETag), "\""), nil
}

// MultipartComplete completes a multipart upload.
func (c *Client) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*omnistore.ObjectMeta, error) {
	completedParts := make([]types.CompletedPart, len(parts))
	for i, etag := range parts {
		completedParts[i] = types.CompletedPart{
			ETag:       aws.String(etag),
			PartNumber: aws.Int32(int32(i + 1)),
		}
	}

	input := &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completedParts,
		},
	}

	result, err := c.s3Client.CompleteMultipartUpload(ctx, input)
	if err != nil {
		return nil, c.mapS3Error(err, "MultipartComplete", bucket, key)
	}

	meta := &omnistore.ObjectMeta{
		ETag:   strings.Trim(aws.ToString(result.ETag), "\""),
		Custom: make(map[string]interface{}),
	}

	return meta, nil
}

// MultipartAbort aborts a multipart upload.
func (c *Client) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	input := &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	}

	_, err := c.s3Client.AbortMultipartUpload(ctx, input)
	if err != nil {
		return c.mapS3Error(err, "MultipartAbort", bucket, key)
	}

	return nil
}

// PresignGet generates a presigned URL for downloading.
func (c *Client) PresignGet(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	presigner := s3.NewPresignClient(c.s3Client)

	input := &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}

	expiry := 15 * time.Minute // Default
	if opts != nil && opts.Expiry > 0 {
		expiry = opts.Expiry
	}

	result, err := presigner.PresignGetObject(ctx, input, func(presignOpts *s3.PresignOptions) {
		presignOpts.Expires = expiry
		// Add custom headers if provided
		if opts != nil && opts.Headers != nil {
			for key, value := range opts.Headers {
				input.ResponseCacheControl = aws.String(value) // Example: could be enhanced
				// Note: AWS Go SDK v2 presigner has limitations on custom headers
				// Headers need to be set on the input object, not presign options
				_ = key // Placeholder for header handling
			}
		}
	})
	if err != nil {
		return nil, c.mapS3Error(err, "PresignGet", bucket, key)
	}

	parsedURL, err := url.Parse(result.URL)
	if err != nil {
		return nil, &omnistore.Error{Op: "PresignGet", Bucket: bucket, Key: key, Err: fmt.Errorf("failed to parse presigned URL: %w", err)}
	}
	return parsedURL, nil
}

// PresignPut generates a presigned URL for uploading.
func (c *Client) PresignPut(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	presigner := s3.NewPresignClient(c.s3Client)

	input := &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}

	if opts != nil && opts.ContentType != "" {
		input.ContentType = aws.String(opts.ContentType)
	}

	expiry := 15 * time.Minute // Default
	if opts != nil && opts.Expiry > 0 {
		expiry = opts.Expiry
	}

	result, err := presigner.PresignPutObject(ctx, input, func(opts *s3.PresignOptions) {
		opts.Expires = expiry
	})
	if err != nil {
		return nil, c.mapS3Error(err, "PresignPut", bucket, key)
	}

	parsedURL, err := url.Parse(result.URL)
	if err != nil {
		return nil, &omnistore.Error{Op: "PresignGet", Bucket: bucket, Key: key, Err: fmt.Errorf("failed to parse presigned URL: %w", err)}
	}
	return parsedURL, nil
}

// Caps returns the capabilities of the S3 driver.
func (c *Client) Caps() omnistore.Capabilities {
	return omnistore.Capabilities{
		Presign:        true, // Supported via S3 presigning
		Multipart:      true, // Supported via S3 multipart uploads
		ServerSideCopy: true, // Supported via CopyObject
		Metadata:       true, // Supported via object metadata
	}
}

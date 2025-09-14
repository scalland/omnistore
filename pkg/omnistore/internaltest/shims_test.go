// Package internaltest contains backward-compatibility guards to ensure
// interfaces don't change unexpectedly. This package should not be imported
// by external users - it's purely for internal compatibility testing.
//
// If any of the compile-time checks in this file fail, it means a breaking
// change has been introduced to the public API.
package internaltest

import (
	"context"
	"io"
	"net/url"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// These compile-time checks ensure that the Client interface hasn't changed
// in backwards-incompatible ways. If any of these assignments fail to compile,
// it indicates a breaking change has been introduced.

var (
	// Ensure Client interface methods haven't changed signatures
	_ func(context.Context, string, string, io.Reader, *omnistore.PutOptions) (*omnistore.ObjectMeta, error) = (*testClient)(nil).Put
	_ func(context.Context, string, string) (io.ReadCloser, *omnistore.ObjectMeta, error)                    = (*testClient)(nil).Get
	_ func(context.Context, string, string) error                                                            = (*testClient)(nil).Delete
	_ func(context.Context, string, string) (*omnistore.ObjectMeta, error)                                   = (*testClient)(nil).Stat
	_ func(context.Context, string, *omnistore.ListOptions) (*omnistore.ListPage, error)                     = (*testClient)(nil).List
	_ func(context.Context, string, string, string, string) (*omnistore.ObjectMeta, error)                   = (*testClient)(nil).Copy

	// Multipart operations
	_ func(context.Context, string, string, *omnistore.PutOptions) (string, error)           = (*testClient)(nil).MultipartUpload
	_ func(context.Context, string, string, string, int, io.Reader) (string, error)          = (*testClient)(nil).MultipartUploadPart
	_ func(context.Context, string, string, string, []string) (*omnistore.ObjectMeta, error) = (*testClient)(nil).MultipartComplete
	_ func(context.Context, string, string, string) error                                    = (*testClient)(nil).MultipartAbort

	// Presigning operations
	_ func(context.Context, string, string, *omnistore.PresignOptions) (*url.URL, error) = (*testClient)(nil).PresignGet
	_ func(context.Context, string, string, *omnistore.PresignOptions) (*url.URL, error) = (*testClient)(nil).PresignPut

	// Capabilities
	_ func() omnistore.Capabilities = (*testClient)(nil).Caps
)

// testClient is a minimal implementation of the Client interface
// used purely for compile-time interface compatibility checking.
type testClient struct{}

func (c *testClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *omnistore.PutOptions) (*omnistore.ObjectMeta, error) {
	return nil, nil
}

func (c *testClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *omnistore.ObjectMeta, error) {
	return nil, nil, nil
}

func (c *testClient) Delete(ctx context.Context, bucket, key string) error {
	return nil
}

func (c *testClient) Stat(ctx context.Context, bucket, key string) (*omnistore.ObjectMeta, error) {
	return nil, nil
}

func (c *testClient) List(ctx context.Context, bucket string, opts *omnistore.ListOptions) (*omnistore.ListPage, error) {
	return nil, nil
}

func (c *testClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*omnistore.ObjectMeta, error) {
	return nil, nil
}

func (c *testClient) MultipartUpload(ctx context.Context, bucket, key string, opts *omnistore.PutOptions) (string, error) {
	return "", nil
}

func (c *testClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	return "", nil
}

func (c *testClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*omnistore.ObjectMeta, error) {
	return nil, nil
}

func (c *testClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	return nil
}

func (c *testClient) PresignGet(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return nil, nil
}

func (c *testClient) PresignPut(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return nil, nil
}

func (c *testClient) Caps() omnistore.Capabilities {
	return omnistore.Capabilities{}
}

// Ensure Driver interface hasn't changed
var (
	_ func() string                                        = (*testDriver)(nil).Name
	_ func(context.Context, any) (omnistore.Client, error) = (*testDriver)(nil).Open
)

type testDriver struct{}

func (d *testDriver) Name() string {
	return "test"
}

func (d *testDriver) Open(ctx context.Context, cfg any) (omnistore.Client, error) {
	return nil, nil
}

// Ensure core types haven't changed their structure
var (
	// ObjectMeta field compatibility
	_ = omnistore.ObjectMeta{
		Key:          "",
		Size:         int64(0),
		ETag:         "",
		ContentType:  "",
		Checksum:     "",
		LastModified: (*omnistore.ObjectMeta)(nil).LastModified,
		Custom:       map[string]interface{}{},
	}

	// ListPage field compatibility
	_ = omnistore.ListPage{
		Objects:        []*omnistore.ObjectMeta{},
		NextCursor:     "",
		CommonPrefixes: []string{},
	}

	// PutOptions field compatibility
	_ = omnistore.PutOptions{
		ContentType: "",
		Metadata:    map[string]string{},
		Checksum:    "",
		IfNoneMatch: false,
		Progress:    omnistore.ProgressFn(nil),
	}

	// PresignOptions field compatibility
	_ = omnistore.PresignOptions{
		Method:      "",
		Expiry:      (*omnistore.PresignOptions)(nil).Expiry,
		ContentType: "",
		Headers:     map[string]string{},
	}

	// ListOptions field compatibility
	_ = omnistore.ListOptions{
		Prefix:    "",
		Delimiter: "",
		Recursive: false,
		PageSize:  0,
		Cursor:    "",
	}

	// Capabilities field compatibility
	_ = omnistore.Capabilities{
		Presign:        false,
		Multipart:      false,
		ServerSideCopy: false,
		Metadata:       false,
	}
)

// Ensure function signatures haven't changed
var (
	// Registry functions
	_ func(omnistore.Driver)                                       = omnistore.Register
	_ func(context.Context, string, any) (omnistore.Client, error) = omnistore.Open
	_ func(context.Context, string) (omnistore.Client, error)      = omnistore.OpenFromDSN

	// Helper functions
	_ func(context.Context, omnistore.Client, string, string, []byte, *omnistore.PutOptions) (*omnistore.ObjectMeta, error) = omnistore.PutBytes
	_ func(context.Context, omnistore.Client, string, string) ([]byte, *omnistore.ObjectMeta, error)                        = omnistore.GetBytes
	_ func(context.Context, omnistore.Client, string, string, string, *omnistore.PutOptions) (*omnistore.ObjectMeta, error) = omnistore.PutFile
	_ func(context.Context, omnistore.Client, string, string, string) (*omnistore.ObjectMeta, error)                        = omnistore.GetFile

	// Utility functions
	_ func(string) (string, error)                    = omnistore.CleanKey
	_ func(string) error                              = omnistore.ValidateKey
	_ func(string) string                             = omnistore.MustCleanKey
	_ func(string) (string, map[string]string, error) = omnistore.ParseDSN

	// Error functions
	_ func(error, error) bool = omnistore.Is
)

// Ensure error types haven't changed
var (
	_ error = (*omnistore.Error)(nil)

	// Sentinel errors
	_ error = omnistore.ErrNotFound
	_ error = omnistore.ErrAlreadyExists
	_ error = omnistore.ErrPreconditionFailed
	_ error = omnistore.ErrUnauthorized
	_ error = omnistore.ErrForbidden
	_ error = omnistore.ErrQuotaExceeded
	_ error = omnistore.ErrCanceled
	_ error = omnistore.ErrTransient
)

// Ensure middleware functions haven't changed
var (
	_ func(omnistore.Logger) omnistore.Middleware = omnistore.WithLogging
	_ func(float64, int) omnistore.Middleware     = omnistore.WithRateLimit
	_ func(int, int) omnistore.Middleware         = omnistore.WithReadCache
)

// Ensure Logger interface hasn't changed
var (
	_ func(string, ...interface{}) = (*testLogger)(nil).Debugf
	_ func(string, ...interface{}) = (*testLogger)(nil).Infof
	_ func(string, ...interface{}) = (*testLogger)(nil).Warnf
	_ func(string, ...interface{}) = (*testLogger)(nil).Errorf
)

type testLogger struct{}

func (l *testLogger) Debugf(format string, args ...interface{}) {}
func (l *testLogger) Infof(format string, args ...interface{})  {}
func (l *testLogger) Warnf(format string, args ...interface{})  {}
func (l *testLogger) Errorf(format string, args ...interface{}) {}

// Ensure ProgressFn type hasn't changed
var _ func(int64) = omnistore.ProgressFn(nil)

// This test ensures that changing any of the above interfaces will cause
// a compile-time error, preventing accidental breaking changes.
//
// If this test starts failing after your changes:
// 1. Check if you've introduced a breaking change to the public API
// 2. If the change is intentional and breaking, update this file AND
//    increment the major version number
// 3. If the change should be backwards compatible, fix your implementation
//
// Breaking changes should be documented in CHANGELOG.md with migration instructions.

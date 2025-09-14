package omnistore

import (
	"context"
	"io"
	"net/url"
	"reflect"
	"testing"
)

func TestOpenFromDSN_FilesystemHappyPath(t *testing.T) {
	// Register a mock filesystem driver
	mockDriver := &mockDriver{
		name:   "file",
		config: nil, // Will be set by Open call
	}
	Register(mockDriver)
	defer func() {
		// Clean up
		driversMu.Lock()
		delete(drivers, "file")
		driversMu.Unlock()
	}()

	ctx := context.Background()
	dsn := "file:///tmp/test-storage"

	_, err := OpenFromDSN(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenFromDSN failed: %v", err)
	}

	// Verify the config was passed correctly
	if mockDriver.config == nil {
		t.Fatal("Expected config to be passed to driver")
	}

	configMap, ok := mockDriver.config.(map[string]string)
	if !ok {
		t.Fatalf("Expected config to be map[string]string, got %T", mockDriver.config)
	}

	expectedBasePath := "/tmp/test-storage"
	if basePath := configMap["path"]; basePath != expectedBasePath {
		t.Errorf("Expected path %q, got %q", expectedBasePath, basePath)
	}
}

func TestOpenFromDSN_S3HappyPath(t *testing.T) {
	// Register a mock S3 driver
	mockDriver := &mockDriver{
		name:   "s3",
		config: nil, // Will be set by Open call
	}
	Register(mockDriver)
	defer func() {
		// Clean up
		driversMu.Lock()
		delete(drivers, "s3")
		driversMu.Unlock()
	}()

	ctx := context.Background()
	dsn := "s3://mykey:mysecret@us-west-2?bucket=mybucket&endpoint=http://localhost:9000&force_path_style=true"

	_, err := OpenFromDSN(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenFromDSN failed: %v", err)
	}

	// Verify the config was passed correctly
	if mockDriver.config == nil {
		t.Fatal("Expected config to be passed to driver")
	}

	configMap, ok := mockDriver.config.(map[string]interface{})
	if !ok {
		t.Fatalf("Expected config to be map[string]interface{}, got %T", mockDriver.config)
	}

	// Verify S3-specific config
	expectedValues := map[string]interface{}{
		"Region":          "us-west-2",
		"Bucket":          "mybucket",
		"AccessKeyID":     "mykey",
		"SecretAccessKey": "mysecret",
		"Endpoint":        "http://localhost:9000",
		"ForcePathStyle":  true,
	}

	for key, expected := range expectedValues {
		actual := configMap[key]
		if !reflect.DeepEqual(actual, expected) {
			t.Errorf("Expected %s to be %v, got %v", key, expected, actual)
		}
	}

	// Verify common config is present
	if _, ok := configMap["Common"]; !ok {
		t.Error("Expected Common config to be present")
	}
}

func TestOpenFromDSN_S3WithBucketInPath(t *testing.T) {
	// Register a mock S3 driver
	mockDriver := &mockDriver{
		name:   "s3",
		config: nil,
	}
	Register(mockDriver)
	defer func() {
		driversMu.Lock()
		delete(drivers, "s3")
		driversMu.Unlock()
	}()

	ctx := context.Background()
	dsn := "s3://mykey:mysecret@us-east-1/mybucket/prefix?endpoint=http://localhost:9000"

	_, err := OpenFromDSN(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenFromDSN failed: %v", err)
	}

	configMap := mockDriver.config.(map[string]interface{})

	// Bucket should be extracted from path
	if bucket := configMap["Bucket"]; bucket != "mybucket" {
		t.Errorf("Expected Bucket to be 'mybucket', got %v", bucket)
	}
}

func TestOpenFromDSN_InvalidDSN(t *testing.T) {
	ctx := context.Background()

	testCases := []struct {
		name string
		dsn  string
	}{
		{"empty DSN", ""},
		{"no scheme", "://test"},
		{"invalid URL", "ht tp://invalid"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, err := OpenFromDSN(ctx, tc.dsn)
			if err == nil {
				t.Error("Expected error for invalid DSN")
			}
			if client != nil {
				t.Error("Expected client to be nil on error")
			}
		})
	}
}

func TestOpenFromDSN_UnknownDriver(t *testing.T) {
	ctx := context.Background()
	dsn := "unknown://test"

	client, err := OpenFromDSN(ctx, dsn)
	if err == nil {
		t.Error("Expected error for unknown driver")
	}
	if client != nil {
		t.Error("Expected client to be nil on error")
	}

	// Verify error is properly wrapped
	omnistoreErr := AsErr(err)
	if omnistoreErr == nil {
		t.Error("Expected error to be wrapped as omnistore.Error")
	}
}

func TestConvertToCommonConfig(t *testing.T) {
	cfg := map[string]string{
		"user_agent":        "test-agent/1.0",
		"retry_max":         "5",
		"retry_backoff_min": "100ms",
		"retry_backoff_max": "30s",
		"invalid_retry_max": "not-a-number",
		"invalid_duration":  "not-a-duration",
	}

	common := convertToCommonConfig(cfg)

	if common.UserAgent != "test-agent/1.0" {
		t.Errorf("Expected UserAgent 'test-agent/1.0', got %q", common.UserAgent)
	}

	if common.RetryMax != 5 {
		t.Errorf("Expected RetryMax 5, got %d", common.RetryMax)
	}

	expectedMin := 100000000 // 100ms in nanoseconds
	if int(common.RetryBackoffMin) != expectedMin {
		t.Errorf("Expected RetryBackoffMin %d, got %d", expectedMin, int(common.RetryBackoffMin))
	}

	expectedMax := 30000000000 // 30s in nanoseconds
	if int(common.RetryBackoffMax) != expectedMax {
		t.Errorf("Expected RetryBackoffMax %d, got %d", expectedMax, int(common.RetryBackoffMax))
	}

	// Verify logger is set
	if common.Logger == nil {
		t.Error("Expected Logger to be non-nil")
	}
}

func TestConvertToDriverConfig_UnknownScheme(t *testing.T) {
	cfg := map[string]string{
		"key1": "value1",
		"key2": "value2",
	}

	result, err := convertToDriverConfig("unknown", cfg)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Should return the original map for unknown schemes
	resultMap, ok := result.(map[string]string)
	if !ok {
		t.Fatalf("Expected map[string]string, got %T", result)
	}

	if !reflect.DeepEqual(resultMap, cfg) {
		t.Errorf("Expected original config map, got %v", resultMap)
	}
}

// mockDriver is a test helper that implements the Driver interface
type mockDriver struct {
	name   string
	config interface{}
}

func (m *mockDriver) Name() string {
	return m.name
}

func (m *mockDriver) Open(ctx context.Context, cfg interface{}) (Client, error) {
	m.config = cfg
	return &mockClient{}, nil
}

// mockClient is a test helper that implements the Client interface
type mockClient struct{}

func (m *mockClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	return nil, nil
}

func (m *mockClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	return nil, nil, nil
}

func (m *mockClient) Delete(ctx context.Context, bucket, key string) error {
	return nil
}

func (m *mockClient) Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error) {
	return nil, nil
}

func (m *mockClient) List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error) {
	return &ListPage{}, nil
}

func (m *mockClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	return nil, nil
}

func (m *mockClient) MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error) {
	return "", nil
}

func (m *mockClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	return "", nil
}

func (m *mockClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error) {
	return nil, nil
}

func (m *mockClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	return nil
}

func (m *mockClient) PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	return nil, nil
}

func (m *mockClient) PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	return nil, nil
}

func (m *mockClient) Caps() Capabilities {
	return Capabilities{
		Presign:        false,
		Multipart:      false,
		ServerSideCopy: false,
		Metadata:       false,
	}
}

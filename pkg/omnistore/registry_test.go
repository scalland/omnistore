package omnistore

import (
	"context"
	"io"
	"net/url"
	"testing"
	"time"
)

// fakeDriver implements Driver for testing purposes.
type fakeDriver struct {
	name   string
	client Client
	err    error
}

func (d *fakeDriver) Name() string {
	return d.name
}

func (d *fakeDriver) Open(ctx context.Context, cfg any) (Client, error) {
	if d.err != nil {
		return nil, d.err
	}
	return d.client, nil
}

// fakeClient implements Client for testing purposes.
type fakeClient struct {
	putError    error
	getError    error
	deleteError error
	statError   error
	listError   error
	copyError   error
}

func (c *fakeClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	if c.putError != nil {
		return nil, c.putError
	}
	return &ObjectMeta{Size: 100, ETag: "test-etag"}, nil
}

func (c *fakeClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	if c.getError != nil {
		return nil, nil, c.getError
	}
	return io.NopCloser(nil), &ObjectMeta{Size: 100, ETag: "test-etag"}, nil
}

func (c *fakeClient) Delete(ctx context.Context, bucket, key string) error {
	return c.deleteError
}

func (c *fakeClient) Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error) {
	if c.statError != nil {
		return nil, c.statError
	}
	return &ObjectMeta{Size: 100, ETag: "test-etag"}, nil
}

func (c *fakeClient) List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error) {
	if c.listError != nil {
		return nil, c.listError
	}
	return &ListPage{Objects: []*ObjectMeta{{Size: 100, ETag: "test-etag"}}}, nil
}

func (c *fakeClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	if c.copyError != nil {
		return nil, c.copyError
	}
	return &ObjectMeta{Size: 100, ETag: "test-etag"}, nil
}

func (c *fakeClient) MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error) {
	return "upload-id", nil
}

func (c *fakeClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	return "part-etag", nil
}

func (c *fakeClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error) {
	return &ObjectMeta{Size: 1000, ETag: "complete-etag"}, nil
}

func (c *fakeClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	return nil
}

func (c *fakeClient) PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	return &url.URL{Scheme: "https", Host: "example.com", Path: "/test"}, nil
}

func (c *fakeClient) PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	return &url.URL{Scheme: "https", Host: "example.com", Path: "/test"}, nil
}

func (c *fakeClient) Caps() Capabilities {
	return Capabilities{
		Presign:        true,
		Multipart:      true,
		ServerSideCopy: true,
		Metadata:       true,
	}
}

func TestRegister(t *testing.T) {
	// Clear drivers before test to avoid conflicts
	driversMu.Lock()
	originalDrivers := drivers
	drivers = make(map[string]Driver)
	driversMu.Unlock()
	defer func() {
		driversMu.Lock()
		drivers = originalDrivers
		driversMu.Unlock()
	}()

	t.Run("successful registration", func(t *testing.T) {
		driver := &fakeDriver{name: "test-driver"}

		Register(driver)

		driversMu.RLock()
		registered := drivers["test-driver"]
		driversMu.RUnlock()

		if registered != driver {
			t.Errorf("Driver not registered correctly")
		}
	})

	t.Run("panic on duplicate registration", func(t *testing.T) {
		driver1 := &fakeDriver{name: "duplicate-driver"}
		driver2 := &fakeDriver{name: "duplicate-driver"}

		Register(driver1)

		defer func() {
			if r := recover(); r == nil {
				t.Errorf("Register should panic on duplicate driver name")
			}
		}()

		Register(driver2)
	})

	t.Run("panic on empty driver name", func(t *testing.T) {
		driver := &fakeDriver{name: ""}

		defer func() {
			if r := recover(); r == nil {
				t.Errorf("Register should panic on empty driver name")
			}
		}()

		Register(driver)
	})
}

func TestOpen(t *testing.T) {
	// Clear drivers before test to avoid conflicts
	driversMu.Lock()
	originalDrivers := drivers
	drivers = make(map[string]Driver)
	driversMu.Unlock()
	defer func() {
		driversMu.Lock()
		drivers = originalDrivers
		driversMu.Unlock()
	}()

	ctx := context.Background()

	t.Run("successful open", func(t *testing.T) {
		expectedClient := &fakeClient{}
		driver := &fakeDriver{
			name:   "success-driver",
			client: expectedClient,
		}

		Register(driver)

		client, err := Open(ctx, "success-driver", map[string]string{"key": "value"})
		if err != nil {
			t.Errorf("Open failed: %v", err)
		}

		if client == nil {
			t.Errorf("Open returned nil client")
		}
	})

	t.Run("unknown driver scheme", func(t *testing.T) {
		_, err := Open(ctx, "unknown-scheme", nil)

		if err == nil {
			t.Errorf("Open should fail for unknown scheme")
		}

		omnistoreErr := AsErr(err)
		if omnistoreErr == nil {
			t.Errorf("Error should be an omnistore Error")
		}

		if omnistoreErr.Op != "Open" {
			t.Errorf("Error Op should be 'Open', got %q", omnistoreErr.Op)
		}
	})

	t.Run("driver open fails", func(t *testing.T) {
		expectedErr := ErrUnauthorized
		driver := &fakeDriver{
			name: "failing-driver",
			err:  expectedErr,
		}

		Register(driver)

		_, err := Open(ctx, "failing-driver", nil)

		if err == nil {
			t.Errorf("Open should fail when driver.Open fails")
		}

		omnistoreErr := AsErr(err)
		if omnistoreErr == nil {
			t.Errorf("Error should be an omnistore Error")
		}

		if omnistoreErr.Op != "Open" {
			t.Errorf("Error Op should be 'Open', got %q", omnistoreErr.Op)
		}

		// Check that the underlying error is wrapped
		if !Is(err, expectedErr) {
			t.Errorf("Underlying error should be accessible via errors.Is")
		}
	})
}

func TestListDrivers(t *testing.T) {
	// Clear drivers before test to avoid conflicts
	driversMu.Lock()
	originalDrivers := drivers
	drivers = make(map[string]Driver)
	driversMu.Unlock()
	defer func() {
		driversMu.Lock()
		drivers = originalDrivers
		driversMu.Unlock()
	}()

	t.Run("no drivers registered", func(t *testing.T) {
		drivers_list := ListDrivers()
		if len(drivers_list) != 0 {
			t.Errorf("Expected empty driver list, got %v", drivers_list)
		}
	})

	t.Run("multiple drivers registered", func(t *testing.T) {
		driver1 := &fakeDriver{name: "driver1"}
		driver2 := &fakeDriver{name: "driver2"}
		driver3 := &fakeDriver{name: "driver3"}

		Register(driver1)
		Register(driver2)
		Register(driver3)

		drivers_list := ListDrivers()
		if len(drivers_list) != 3 {
			t.Errorf("Expected 3 drivers, got %d", len(drivers_list))
		}

		// Check that all driver names are present
		driverMap := make(map[string]bool)
		for _, name := range drivers_list {
			driverMap[name] = true
		}

		expectedDrivers := []string{"driver1", "driver2", "driver3"}
		for _, expected := range expectedDrivers {
			if !driverMap[expected] {
				t.Errorf("Driver %q not found in list", expected)
			}
		}
	})
}

func TestConcurrentAccess(t *testing.T) {
	// Clear drivers before test to avoid conflicts
	driversMu.Lock()
	originalDrivers := drivers
	drivers = make(map[string]Driver)
	driversMu.Unlock()
	defer func() {
		driversMu.Lock()
		drivers = originalDrivers
		driversMu.Unlock()
	}()

	ctx := context.Background()

	// Register a driver for concurrent access testing
	driver := &fakeDriver{
		name:   "concurrent-driver",
		client: &fakeClient{},
	}
	Register(driver)

	// Test concurrent Open calls
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- true }()
			_, err := Open(ctx, "concurrent-driver", nil)
			if err != nil {
				t.Errorf("Concurrent Open failed: %v", err)
			}
		}()
	}

	// Test concurrent ListDrivers calls
	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- true }()
			drivers_list := ListDrivers()
			if len(drivers_list) == 0 {
				t.Errorf("ListDrivers returned empty list during concurrent access")
			}
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < 20; i++ {
		select {
		case <-done:
		case <-time.After(1 * time.Second):
			t.Errorf("Timeout waiting for concurrent operations to complete")
		}
	}
}

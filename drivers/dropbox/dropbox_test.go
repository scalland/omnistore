package dropbox

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type mockTransport struct {
	handler http.Handler
}

func (m *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	m.handler.ServeHTTP(w, req)
	return w.Result(), nil
}

func setupMockClient(handler http.Handler) *Client {
	config := &Config{
		AccessToken: "test-token",
		BaseURL:     "https://mock-api.dropbox.com/2",
	}

	client := &Client{
		config:  config,
		baseURL: config.BaseURL,
		httpClient: &http.Client{
			Transport: &mockTransport{handler: handler},
		},
	}

	return client
}

func TestDropboxDriver_Name(t *testing.T) {
	driver := &Driver{}
	if name := driver.Name(); name != "dropbox" {
		t.Errorf("Expected driver name 'dropbox', got %s", name)
	}
}

func TestDropboxDriver_Open(t *testing.T) {
	driver := &Driver{}

	// Test with valid config
	config := &Config{
		AccessToken: "test-token",
	}

	ctx := context.Background()
	client, err := driver.Open(ctx, config)
	if err != nil {
		t.Fatalf("Failed to open client: %v", err)
	}

	if client == nil {
		t.Fatal("Expected client to be non-nil")
	}

	// Test with map config (DSN parsing)
	mapConfig := map[string]string{
		"access_token": "test-token",
	}

	client2, err := driver.Open(ctx, mapConfig)
	if err != nil {
		t.Fatalf("Failed to open client with map config: %v", err)
	}

	if client2 == nil {
		t.Fatal("Expected client2 to be non-nil")
	}

	// Test with missing access token
	invalidConfig := &Config{}
	_, err = driver.Open(ctx, invalidConfig)
	if err == nil {
		t.Fatal("Expected error for missing access token")
	}
}

func TestDropboxClient_Put(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/upload" {
			t.Errorf("Expected path /files/upload, got %s", r.URL.Path)
		}

		if r.Method != "POST" {
			t.Errorf("Expected POST method, got %s", r.Method)
		}

		// Check authorization header
		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-token" {
			t.Errorf("Expected Bearer token, got %s", auth)
		}

		// Mock successful upload response
		metadata := DropboxMetadata{
			Tag:            "file",
			Name:           "test.txt",
			PathLower:      "/bucket/test.txt",
			PathDisplay:    "/bucket/test.txt",
			ID:             "test-file-id",
			ServerModified: time.Now(),
			Rev:            "test-rev",
			Size:           11,
			ContentHash:    "test-hash",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(metadata)
	})

	client := setupMockClient(handler)
	ctx := context.Background()

	data := strings.NewReader("Hello World")
	meta, err := client.Put(ctx, "bucket", "test.txt", data, nil)
	if err != nil {
		t.Fatalf("Put failed: %v", err)
	}

	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	if meta.Size != 11 {
		t.Errorf("Expected size 11, got %d", meta.Size)
	}

	if meta.ETag != "test-rev" {
		t.Errorf("Expected ETag 'test-rev', got %s", meta.ETag)
	}
}

func TestDropboxClient_Get(t *testing.T) {
	testContent := "Hello World"

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/download" {
			t.Errorf("Expected path /files/download, got %s", r.URL.Path)
		}

		if r.Method != "POST" {
			t.Errorf("Expected POST method, got %s", r.Method)
		}

		// Mock successful download response with metadata header
		metadata := DropboxMetadata{
			Tag:            "file",
			Name:           "test.txt",
			PathLower:      "/bucket/test.txt",
			PathDisplay:    "/bucket/test.txt",
			ID:             "test-file-id",
			ServerModified: time.Now(),
			Rev:            "test-rev",
			Size:           int64(len(testContent)),
			ContentHash:    "test-hash",
		}

		metadataJSON, _ := json.Marshal(metadata)
		w.Header().Set("Dropbox-API-Result", string(metadataJSON))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte(testContent))
	})

	client := setupMockClient(handler)
	ctx := context.Background()

	rc, meta, err := client.Get(ctx, "bucket", "test.txt")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	if rc == nil {
		t.Fatal("Expected ReadCloser to be non-nil")
	}
	defer rc.Close()

	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	// Read content
	content, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("Failed to read content: %v", err)
	}

	if string(content) != testContent {
		t.Errorf("Expected content '%s', got '%s'", testContent, string(content))
	}

	if meta.Size != int64(len(testContent)) {
		t.Errorf("Expected size %d, got %d", len(testContent), meta.Size)
	}
}

func TestDropboxClient_Delete(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/delete_v2" {
			t.Errorf("Expected path /files/delete_v2, got %s", r.URL.Path)
		}

		if r.Method != "POST" {
			t.Errorf("Expected POST method, got %s", r.Method)
		}

		// Mock successful delete response
		response := map[string]interface{}{
			".tag": "file",
			"name": "test.txt",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	})

	client := setupMockClient(handler)
	ctx := context.Background()

	err := client.Delete(ctx, "bucket", "test.txt")
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
}

func TestDropboxClient_Stat(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/get_metadata" {
			t.Errorf("Expected path /files/get_metadata, got %s", r.URL.Path)
		}

		if r.Method != "POST" {
			t.Errorf("Expected POST method, got %s", r.Method)
		}

		// Mock successful metadata response
		metadata := DropboxMetadata{
			Tag:            "file",
			Name:           "test.txt",
			PathLower:      "/bucket/test.txt",
			PathDisplay:    "/bucket/test.txt",
			ID:             "test-file-id",
			ServerModified: time.Now(),
			Rev:            "test-rev",
			Size:           11,
			ContentHash:    "test-hash",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(metadata)
	})

	client := setupMockClient(handler)
	ctx := context.Background()

	meta, err := client.Stat(ctx, "bucket", "test.txt")
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}

	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	if meta.Size != 11 {
		t.Errorf("Expected size 11, got %d", meta.Size)
	}

	if meta.ETag != "test-rev" {
		t.Errorf("Expected ETag 'test-rev', got %s", meta.ETag)
	}
}

func TestDropboxClient_List(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/list_folder" {
			t.Errorf("Expected path /files/list_folder, got %s", r.URL.Path)
		}

		if r.Method != "POST" {
			t.Errorf("Expected POST method, got %s", r.Method)
		}

		// Mock successful list response
		listResponse := DropboxListResponse{
			Entries: []DropboxMetadata{
				{
					Tag:            "file",
					Name:           "file1.txt",
					PathLower:      "/bucket/file1.txt",
					PathDisplay:    "/bucket/file1.txt",
					ID:             "file1-id",
					ServerModified: time.Now(),
					Rev:            "file1-rev",
					Size:           10,
					ContentHash:    "file1-hash",
				},
				{
					Tag:            "file",
					Name:           "file2.txt",
					PathLower:      "/bucket/file2.txt",
					PathDisplay:    "/bucket/file2.txt",
					ID:             "file2-id",
					ServerModified: time.Now(),
					Rev:            "file2-rev",
					Size:           20,
					ContentHash:    "file2-hash",
				},
			},
			HasMore: false,
			Cursor:  "",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(listResponse)
	})

	client := setupMockClient(handler)
	ctx := context.Background()

	page, err := client.List(ctx, "bucket", nil)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}

	if page == nil {
		t.Fatal("Expected ListPage to be non-nil")
	}

	if len(page.Objects) != 2 {
		t.Errorf("Expected 2 objects, got %d", len(page.Objects))
	}

	if page.Objects[0].Size != 10 {
		t.Errorf("Expected first object size 10, got %d", page.Objects[0].Size)
	}

	if page.Objects[1].Size != 20 {
		t.Errorf("Expected second object size 20, got %d", page.Objects[1].Size)
	}
}

func TestDropboxClient_Copy(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/copy_v2" {
			t.Errorf("Expected path /files/copy_v2, got %s", r.URL.Path)
		}

		if r.Method != "POST" {
			t.Errorf("Expected POST method, got %s", r.Method)
		}

		// Mock successful copy response
		metadata := DropboxMetadata{
			Tag:            "file",
			Name:           "copied.txt",
			PathLower:      "/bucket/copied.txt",
			PathDisplay:    "/bucket/copied.txt",
			ID:             "copied-file-id",
			ServerModified: time.Now(),
			Rev:            "copied-rev",
			Size:           11,
			ContentHash:    "copied-hash",
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(metadata)
	})

	client := setupMockClient(handler)
	ctx := context.Background()

	meta, err := client.Copy(ctx, "bucket", "source.txt", "bucket", "copied.txt")
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	if meta == nil {
		t.Fatal("Expected metadata to be non-nil")
	}

	if meta.Size != 11 {
		t.Errorf("Expected size 11, got %d", meta.Size)
	}

	if meta.ETag != "copied-rev" {
		t.Errorf("Expected ETag 'copied-rev', got %s", meta.ETag)
	}
}

func TestDropboxClient_Caps(t *testing.T) {
	client := &Client{}
	caps := client.Caps()

	if caps.Presign {
		t.Error("Expected Presign to be false")
	}

	if caps.Multipart {
		t.Error("Expected Multipart to be false")
	}

	if !caps.ServerSideCopy {
		t.Error("Expected ServerSideCopy to be true")
	}

	if caps.Metadata {
		t.Error("Expected Metadata to be false")
	}
}

func TestDropboxClient_UnsupportedOperations(t *testing.T) {
	client := &Client{}
	ctx := context.Background()

	// Test unsupported multipart operations
	_, err := client.MultipartUpload(ctx, "bucket", "key", nil)
	if err == nil {
		t.Error("Expected error for unsupported MultipartUpload")
	}

	_, err = client.MultipartUploadPart(ctx, "bucket", "key", "upload-id", 1, nil)
	if err == nil {
		t.Error("Expected error for unsupported MultipartUploadPart")
	}

	_, err = client.MultipartComplete(ctx, "bucket", "key", "upload-id", nil)
	if err == nil {
		t.Error("Expected error for unsupported MultipartComplete")
	}

	err = client.MultipartAbort(ctx, "bucket", "key", "upload-id")
	if err == nil {
		t.Error("Expected error for unsupported MultipartAbort")
	}

	// Test unsupported presign operations
	_, err = client.PresignGet(ctx, "bucket", "key", nil)
	if err == nil {
		t.Error("Expected error for unsupported PresignGet")
	}

	_, err = client.PresignPut(ctx, "bucket", "key", nil)
	if err == nil {
		t.Error("Expected error for unsupported PresignPut")
	}
}

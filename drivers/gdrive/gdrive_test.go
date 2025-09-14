package gdrive

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// mockHTTPClient is a helper to create an HTTP client that uses a test server
func mockHTTPClient(handler http.Handler) *http.Client {
	server := httptest.NewServer(handler)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
		},
	}
	// Override the default transport to redirect to our test server
	originalTransport := client.Transport
	client.Transport = &mockTransport{
		server:    server,
		transport: originalTransport,
	}
	return client
}

type mockTransport struct {
	server    *httptest.Server
	transport http.RoundTripper
}

func (t *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Redirect all requests to our test server
	req.URL.Scheme = t.server.URL[:strings.Index(t.server.URL, "://")+3][:len("http")]
	req.URL.Host = strings.TrimPrefix(t.server.URL, req.URL.Scheme+"://")
	return t.transport.RoundTrip(req)
}

func TestDriver_Name(t *testing.T) {
	driver := &Driver{}
	if driver.Name() != "gdrive" {
		t.Errorf("Expected name 'gdrive', got %q", driver.Name())
	}
}

func TestDriver_Open(t *testing.T) {
	driver := &Driver{}
	ctx := context.Background()

	// Test with proper Config
	config := &Config{
		FolderID:    "test-folder-id",
		AccessToken: "test-access-token",
	}

	client, err := driver.Open(ctx, config)
	if err != nil {
		t.Fatalf("Failed to open client: %v", err)
	}

	gdriveClient, ok := client.(*Client)
	if !ok {
		t.Fatalf("Expected *Client, got %T", client)
	}

	if gdriveClient.config.FolderID != "test-folder-id" {
		t.Errorf("Expected folder ID 'test-folder-id', got %q", gdriveClient.config.FolderID)
	}

	if gdriveClient.config.AccessToken != "test-access-token" {
		t.Errorf("Expected access token 'test-access-token', got %q", gdriveClient.config.AccessToken)
	}

	// Test with map[string]string
	configMap := map[string]string{
		"folder_id":    "map-folder-id",
		"access_token": "map-access-token",
	}

	client, err = driver.Open(ctx, configMap)
	if err != nil {
		t.Fatalf("Failed to open client with map config: %v", err)
	}

	gdriveClient = client.(*Client)
	if gdriveClient.config.FolderID != "map-folder-id" {
		t.Errorf("Expected folder ID 'map-folder-id', got %q", gdriveClient.config.FolderID)
	}

	// Test with path instead of folder_id
	configMap = map[string]string{
		"path":         "/path-folder-id",
		"access_token": "map-access-token",
	}

	client, err = driver.Open(ctx, configMap)
	if err != nil {
		t.Fatalf("Failed to open client with path config: %v", err)
	}

	gdriveClient = client.(*Client)
	if gdriveClient.config.FolderID != "path-folder-id" {
		t.Errorf("Expected folder ID 'path-folder-id', got %q", gdriveClient.config.FolderID)
	}

	// Test missing folder ID
	configMap = map[string]string{
		"access_token": "map-access-token",
	}

	_, err = driver.Open(ctx, configMap)
	if err == nil {
		t.Error("Expected error for missing folder ID")
	}

	// Test missing access token
	configMap = map[string]string{
		"folder_id": "test-folder",
	}

	_, err = driver.Open(ctx, configMap)
	if err == nil {
		t.Error("Expected error for missing access token")
	}

	// Test invalid config type
	_, err = driver.Open(ctx, 42)
	if err == nil {
		t.Error("Expected error for invalid config type")
	}
}

func TestClient_Put(t *testing.T) {
	// Mock HTTP handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock file search (file doesn't exist)
			response := DriveFilesResponse{Files: []DriveFile{}}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		if strings.Contains(r.URL.Path, "/files") && r.Method == "POST" {
			// Mock file upload
			response := DriveFile{
				ID:           "new-file-id",
				Name:         "test.txt",
				Size:         "11",
				MimeType:     "text/plain",
				ModifiedTime: "2023-01-01T12:00:00Z",
				MD5Checksum:  "test-checksum",
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()
	data := strings.NewReader("Hello World")

	meta, err := client.Put(ctx, "test-folder", "test.txt", data, nil)
	if err != nil {
		t.Fatalf("Put failed: %v", err)
	}

	if meta.Size != 11 {
		t.Errorf("Expected size 11, got %d", meta.Size)
	}

	if meta.ContentType != "text/plain" {
		t.Errorf("Expected content type 'text/plain', got %q", meta.ContentType)
	}

	// Test invalid bucket
	_, err = client.Put(ctx, "wrong-bucket", "test.txt", data, nil)
	if err == nil {
		t.Error("Expected error for invalid bucket")
	}

	// Test invalid key
	_, err = client.Put(ctx, "test-folder", "", data, nil)
	if err == nil {
		t.Error("Expected error for invalid key")
	}
}

func TestClient_Put_IfNoneMatch(t *testing.T) {
	// Mock HTTP handler that returns existing file
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock file search (file exists)
			response := DriveFilesResponse{
				Files: []DriveFile{
					{
						ID:           "existing-file-id",
						Name:         "test.txt",
						Size:         "5",
						MimeType:     "text/plain",
						ModifiedTime: "2023-01-01T12:00:00Z",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()
	data := strings.NewReader("Hello")

	// Test with IfNoneMatch - should fail
	opts := &omnistore.PutOptions{IfNoneMatch: true}
	_, err := client.Put(ctx, "test-folder", "test.txt", data, opts)
	if !omnistore.Is(err, omnistore.ErrAlreadyExists) {
		t.Errorf("Expected ErrAlreadyExists, got %v", err)
	}
}

func TestClient_Get(t *testing.T) {
	// Mock HTTP handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" && !strings.Contains(r.URL.RawQuery, "alt=media") {
			// Mock file search
			response := DriveFilesResponse{
				Files: []DriveFile{
					{
						ID:           "test-file-id",
						Name:         "test.txt",
						Size:         "11",
						MimeType:     "text/plain",
						ModifiedTime: "2023-01-01T12:00:00Z",
						MD5Checksum:  "test-checksum",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		if strings.Contains(r.URL.Path, "/files/test-file-id") && strings.Contains(r.URL.RawQuery, "alt=media") {
			// Mock file download
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte("Hello World"))
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	reader, meta, err := client.Get(ctx, "test-folder", "test.txt")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	defer reader.Close()

	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("Failed to read content: %v", err)
	}

	if string(content) != "Hello World" {
		t.Errorf("Expected content 'Hello World', got %q", string(content))
	}

	if meta.Size != 11 {
		t.Errorf("Expected size 11, got %d", meta.Size)
	}

	if meta.ETag != "test-checksum" {
		t.Errorf("Expected ETag 'test-checksum', got %q", meta.ETag)
	}
}

func TestClient_Get_NotFound(t *testing.T) {
	// Mock HTTP handler that returns no files
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock empty file search
			response := DriveFilesResponse{Files: []DriveFile{}}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	_, _, err := client.Get(ctx, "test-folder", "nonexistent.txt")
	if !omnistore.Is(err, omnistore.ErrNotFound) {
		t.Errorf("Expected ErrNotFound, got %v", err)
	}
}

func TestClient_Delete(t *testing.T) {
	// Mock HTTP handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock file search
			response := DriveFilesResponse{
				Files: []DriveFile{
					{
						ID:   "test-file-id",
						Name: "test.txt",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		if strings.Contains(r.URL.Path, "/files/test-file-id") && r.Method == "DELETE" {
			// Mock file deletion
			w.WriteHeader(204)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	err := client.Delete(ctx, "test-folder", "test.txt")
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
}

func TestClient_Delete_NotFound(t *testing.T) {
	// Mock HTTP handler that returns no files
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock empty file search
			response := DriveFilesResponse{Files: []DriveFile{}}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	err := client.Delete(ctx, "test-folder", "nonexistent.txt")
	if !omnistore.Is(err, omnistore.ErrNotFound) {
		t.Errorf("Expected ErrNotFound, got %v", err)
	}
}

func TestClient_Stat(t *testing.T) {
	// Mock HTTP handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock file search
			response := DriveFilesResponse{
				Files: []DriveFile{
					{
						ID:           "test-file-id",
						Name:         "test.txt",
						Size:         "11",
						MimeType:     "text/plain",
						ModifiedTime: "2023-01-01T12:00:00Z",
						MD5Checksum:  "test-checksum",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	meta, err := client.Stat(ctx, "test-folder", "test.txt")
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}

	if meta.Size != 11 {
		t.Errorf("Expected size 11, got %d", meta.Size)
	}

	if meta.ETag != "test-checksum" {
		t.Errorf("Expected ETag 'test-checksum', got %q", meta.ETag)
	}

	if meta.ContentType != "text/plain" {
		t.Errorf("Expected content type 'text/plain', got %q", meta.ContentType)
	}

	// Check custom fields
	if meta.Custom["gdrive_id"] != "test-file-id" {
		t.Errorf("Expected gdrive_id 'test-file-id', got %q", meta.Custom["gdrive_id"])
	}

	if meta.Custom["gdrive_name"] != "test.txt" {
		t.Errorf("Expected gdrive_name 'test.txt', got %q", meta.Custom["gdrive_name"])
	}

	// Check timestamp parsing
	expected := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	if !meta.LastModified.Equal(expected) {
		t.Errorf("Expected timestamp %v, got %v", expected, meta.LastModified)
	}
}

func TestClient_List(t *testing.T) {
	// Mock HTTP handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock file listing
			response := DriveFilesResponse{
				Files: []DriveFile{
					{
						ID:           "file1-id",
						Name:         "prefix-file1.txt",
						Size:         "10",
						MimeType:     "text/plain",
						ModifiedTime: "2023-01-01T12:00:00Z",
						MD5Checksum:  "checksum1",
					},
					{
						ID:           "file2-id",
						Name:         "prefix-file2.txt",
						Size:         "20",
						MimeType:     "text/plain",
						ModifiedTime: "2023-01-02T12:00:00Z",
						MD5Checksum:  "checksum2",
					},
					{
						ID:           "file3-id",
						Name:         "other-file.txt",
						Size:         "30",
						MimeType:     "text/plain",
						ModifiedTime: "2023-01-03T12:00:00Z",
						MD5Checksum:  "checksum3",
					},
				},
			}

			// Filter based on query parameter for prefix
			if strings.Contains(r.URL.RawQuery, "prefix-") {
				// Return only files matching prefix
				response.Files = response.Files[:2] // Only prefix-file1.txt and prefix-file2.txt
			}

			// Handle pageSize parameter
			if pageSize := r.URL.Query().Get("pageSize"); pageSize != "" {
				if pageSize == "1" && len(response.Files) > 1 {
					response.Files = response.Files[:1] // Return only first file
				}
			}

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	// Test list all files
	metas, err := client.List(ctx, "test-folder", nil)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}

	if len(metas.Objects) != 3 {
		t.Errorf("Expected 3 files, got %d", len(metas.Objects))
	}

	// Check first file
	if metas.Objects[0].Size != 10 {
		t.Errorf("Expected first file size 10, got %d", metas.Objects[0].Size)
	}

	if metas.Objects[0].Custom["key"] != "prefix-file1.txt" {
		t.Errorf("Expected key 'prefix-file1.txt', got %q", metas.Objects[0].Custom["key"])
	}

	// Test list with prefix
	opts := &omnistore.ListOptions{Prefix: "prefix-"}
	metas, err = client.List(ctx, "test-folder", opts)
	if err != nil {
		t.Fatalf("List with prefix failed: %v", err)
	}

	if len(metas.Objects) != 2 {
		t.Errorf("Expected 2 files with prefix, got %d", len(metas.Objects))
	}

	// Test list with page size
	opts = &omnistore.ListOptions{PageSize: 1}
	metas, err = client.List(ctx, "test-folder", opts)
	if err != nil {
		t.Fatalf("List with page size failed: %v", err)
	}

	if len(metas.Objects) != 1 {
		t.Errorf("Expected 1 file with page size 1, got %d", len(metas.Objects))
	}
}

func TestClient_Copy(t *testing.T) {
	// Mock HTTP handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock file search for source file
			response := DriveFilesResponse{
				Files: []DriveFile{
					{
						ID:           "source-file-id",
						Name:         "source.txt",
						Size:         "11",
						MimeType:     "text/plain",
						ModifiedTime: "2023-01-01T12:00:00Z",
						MD5Checksum:  "source-checksum",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		if strings.Contains(r.URL.Path, "/copy") && r.Method == "POST" {
			// Mock file copy
			response := DriveFile{
				ID:           "copied-file-id",
				Name:         "destination.txt",
				Size:         "11",
				MimeType:     "text/plain",
				ModifiedTime: "2023-01-01T12:30:00Z",
				MD5Checksum:  "copied-checksum",
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	meta, err := client.Copy(ctx, "test-folder", "source.txt", "test-folder", "destination.txt")
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	if meta.Size != 11 {
		t.Errorf("Expected size 11, got %d", meta.Size)
	}

	if meta.ETag != "copied-checksum" {
		t.Errorf("Expected ETag 'copied-checksum', got %q", meta.ETag)
	}

	if meta.Custom["gdrive_name"] != "destination.txt" {
		t.Errorf("Expected gdrive_name 'destination.txt', got %q", meta.Custom["gdrive_name"])
	}
}

func TestClient_Copy_SourceNotFound(t *testing.T) {
	// Mock HTTP handler that returns no files
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") && r.Method == "GET" {
			// Mock empty file search
			response := DriveFilesResponse{Files: []DriveFile{}}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}

		http.Error(w, "Not found", 404)
	})

	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
		httpClient: mockHTTPClient(handler),
		baseURL:    "https://www.googleapis.com/drive/v3",
	}

	ctx := context.Background()

	_, err := client.Copy(ctx, "test-folder", "nonexistent.txt", "test-folder", "destination.txt")
	if !omnistore.Is(err, omnistore.ErrNotFound) {
		t.Errorf("Expected ErrNotFound, got %v", err)
	}
}

func TestClient_UnsupportedOperations(t *testing.T) {
	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
	}

	ctx := context.Background()

	// Test multipart operations
	_, err := client.MultipartUpload(ctx, "test-folder", "test.txt", nil)
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for MultipartUpload, got %v", err)
	}

	_, err = client.MultipartUploadPart(ctx, "test-folder", "test.txt", "upload-id", 1, nil)
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for MultipartUploadPart, got %v", err)
	}

	_, err = client.MultipartComplete(ctx, "test-folder", "test.txt", "upload-id", nil)
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for MultipartComplete, got %v", err)
	}

	err = client.MultipartAbort(ctx, "test-folder", "test.txt", "upload-id")
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for MultipartAbort, got %v", err)
	}

	// Test presign operations
	_, err = client.PresignGet(ctx, "test-folder", "test.txt", nil)
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for PresignGet, got %v", err)
	}

	_, err = client.PresignPut(ctx, "test-folder", "test.txt", nil)
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for PresignPut, got %v", err)
	}
}

func TestClient_BucketValidation(t *testing.T) {
	client := &Client{
		config: &Config{
			FolderID:    "correct-folder",
			AccessToken: "test-token",
		},
	}

	ctx := context.Background()

	// Test all operations with wrong bucket
	wrongBucket := "wrong-folder"

	_, err := client.Put(ctx, wrongBucket, "test.txt", bytes.NewReader([]byte("test")), nil)
	if err == nil {
		t.Error("Expected error for Put with wrong bucket")
	}

	_, _, err = client.Get(ctx, wrongBucket, "test.txt")
	if err == nil {
		t.Error("Expected error for Get with wrong bucket")
	}

	err = client.Delete(ctx, wrongBucket, "test.txt")
	if err == nil {
		t.Error("Expected error for Delete with wrong bucket")
	}

	_, err = client.Stat(ctx, wrongBucket, "test.txt")
	if err == nil {
		t.Error("Expected error for Stat with wrong bucket")
	}

	_, err = client.List(ctx, wrongBucket, nil)
	if err == nil {
		t.Error("Expected error for List with wrong bucket")
	}

	_, err = client.Copy(ctx, wrongBucket, "src.txt", "correct-folder", "dst.txt")
	if err == nil {
		t.Error("Expected error for Copy with wrong source bucket")
	}

	_, err = client.Copy(ctx, "correct-folder", "src.txt", wrongBucket, "dst.txt")
	if err == nil {
		t.Error("Expected error for Copy with wrong destination bucket")
	}
}

func TestClient_KeyValidation(t *testing.T) {
	client := &Client{
		config: &Config{
			FolderID:    "test-folder",
			AccessToken: "test-token",
		},
	}

	ctx := context.Background()

	// Test with invalid key (path traversal)
	invalidKey := "../../../etc/passwd"

	_, err := client.Put(ctx, "test-folder", invalidKey, bytes.NewReader([]byte("test")), nil)
	if err == nil {
		t.Error("Expected error for Put with invalid key")
	}

	_, _, err = client.Get(ctx, "test-folder", invalidKey)
	if err == nil {
		t.Error("Expected error for Get with invalid key")
	}

	err = client.Delete(ctx, "test-folder", invalidKey)
	if err == nil {
		t.Error("Expected error for Delete with invalid key")
	}

	_, err = client.Stat(ctx, "test-folder", invalidKey)
	if err == nil {
		t.Error("Expected error for Stat with invalid key")
	}

	_, err = client.Copy(ctx, "test-folder", invalidKey, "test-folder", "valid.txt")
	if err == nil {
		t.Error("Expected error for Copy with invalid source key")
	}

	_, err = client.Copy(ctx, "test-folder", "valid.txt", "test-folder", invalidKey)
	if err == nil {
		t.Error("Expected error for Copy with invalid destination key")
	}
}

func TestDriveFileToObjectMeta(t *testing.T) {
	client := &Client{}

	file := &DriveFile{
		ID:           "test-id",
		Name:         "test.txt",
		Size:         "42",
		MimeType:     "text/plain",
		ModifiedTime: "2023-01-01T12:00:00Z",
		MD5Checksum:  "test-checksum",
	}

	meta := client.driveFileToObjectMeta(file)

	if meta.Size != 42 {
		t.Errorf("Expected size 42, got %d", meta.Size)
	}

	if meta.ContentType != "text/plain" {
		t.Errorf("Expected content type 'text/plain', got %q", meta.ContentType)
	}

	if meta.ETag != "test-checksum" {
		t.Errorf("Expected ETag 'test-checksum', got %q", meta.ETag)
	}

	if meta.Custom["gdrive_id"] != "test-id" {
		t.Errorf("Expected gdrive_id 'test-id', got %q", meta.Custom["gdrive_id"])
	}

	if meta.Custom["gdrive_name"] != "test.txt" {
		t.Errorf("Expected gdrive_name 'test.txt', got %q", meta.Custom["gdrive_name"])
	}

	expected := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	if !meta.LastModified.Equal(expected) {
		t.Errorf("Expected timestamp %v, got %v", expected, meta.LastModified)
	}
}

func TestDriveFileToObjectMeta_InvalidSize(t *testing.T) {
	client := &Client{}

	file := &DriveFile{
		ID:           "test-id",
		Name:         "test.txt",
		Size:         "invalid",
		MimeType:     "text/plain",
		ModifiedTime: "2023-01-01T12:00:00Z",
	}

	meta := client.driveFileToObjectMeta(file)

	// Size should remain 0 if parsing fails
	if meta.Size != 0 {
		t.Errorf("Expected size 0 for invalid size, got %d", meta.Size)
	}
}

func TestDriveFileToObjectMeta_InvalidTime(t *testing.T) {
	client := &Client{}

	file := &DriveFile{
		ID:           "test-id",
		Name:         "test.txt",
		Size:         "42",
		MimeType:     "text/plain",
		ModifiedTime: "invalid-time",
	}

	meta := client.driveFileToObjectMeta(file)

	// LastModified should remain zero value if parsing fails
	if !meta.LastModified.IsZero() {
		t.Errorf("Expected zero timestamp for invalid time, got %v", meta.LastModified)
	}
}

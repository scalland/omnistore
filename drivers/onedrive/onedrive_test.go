package onedrive

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

type mockTransport struct {
	handler http.Handler
}

func (t *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func newTestClient(handler http.Handler) *Client {
	return &Client{
		config: &Config{AccessToken: "test-token"},
		httpClient: &http.Client{
			Transport: &mockTransport{handler: handler},
		},
		baseURL:     "https://graph.microsoft.com/v1.0",
		drivePrefix: "/me/drive",
	}
}

func TestDriver_Open(t *testing.T) {
	driver := &Driver{}
	ctx := context.Background()

	// Test with map[string]string
	configMap := map[string]string{
		"access_token": "map-access-token",
		"drive_id":     "map-drive-id",
	}

	client, err := driver.Open(ctx, configMap)
	if err != nil {
		t.Fatalf("Failed to open client with map config: %v", err)
	}

	oneDriveClient, ok := client.(*Client)
	if !ok {
		t.Fatalf("Expected *Client, got %T", client)
	}

	if oneDriveClient.config.AccessToken != "map-access-token" {
		t.Errorf("Expected access token 'map-access-token', got %q", oneDriveClient.config.AccessToken)
	}
	if oneDriveClient.drivePrefix != "/drives/map-drive-id" {
		t.Errorf("Expected drivePrefix '/drives/map-drive-id', got %q", oneDriveClient.drivePrefix)
	}

	// Test missing access token
	_, err = driver.Open(ctx, map[string]string{})
	if err == nil {
		t.Error("Expected error for missing access token")
	}
}

func TestClient_Put(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" || !strings.Contains(r.URL.Path, "/root:/test-bucket/test.txt:/content") {
			http.Error(w, "Bad request", http.StatusBadRequest)
			return
		}

		body, _ := io.ReadAll(r.Body)
		if string(body) != "Hello OneDrive" {
			http.Error(w, "Bad body", http.StatusBadRequest)
			return
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(DriveItem{
			ID:   "123",
			Name: "test.txt",
			Size: int64(len(body)),
			File: &struct {
				MimeType string `json:"mimeType"`
				Hashes   struct {
					Sha1Hash string `json:"sha1Hash"`
				} `json:"hashes"`
			}{MimeType: "text/plain"},
		})
	})

	client := newTestClient(handler)
	data := strings.NewReader("Hello OneDrive")

	meta, err := client.Put(context.Background(), "test-bucket", "test.txt", data, nil)
	if err != nil {
		t.Fatalf("Put failed: %v", err)
	}

	if meta.Size != 14 {
		t.Errorf("Expected size 14, got %d", meta.Size)
	}
	if meta.Key != "test.txt" {
		t.Errorf("Expected key 'test.txt', got %q", meta.Key)
	}
}

func TestClient_Put_IfNoneMatch(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("@microsoft.graph.conflictBehavior") != "fail" {
			http.Error(w, "Missing conflict behavior query param", http.StatusBadRequest)
			return
		}
		// Simulate conflict
		http.Error(w, "Conflict", http.StatusConflict)
	})

	client := newTestClient(handler)
	data := strings.NewReader("data")
	opts := &omnistore.PutOptions{IfNoneMatch: true}

	_, err := client.Put(context.Background(), "bucket", "key.txt", data, opts)
	if !omnistore.Is(err, omnistore.ErrAlreadyExists) {
		t.Errorf("Expected ErrAlreadyExists, got %v", err)
	}
}

func TestClient_Get(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// First call is Stat to get metadata
		if r.Method == "GET" && strings.Contains(r.URL.Path, "/root:/bucket/key.txt") && !strings.HasSuffix(r.URL.Path, "/content") {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(DriveItem{
				ID:          "123",
				Name:        "key.txt",
				Size:        12,
				DownloadURL: "http://localhost/download",
			})
			return
		}
		// Second call is to the download URL
		if r.Method == "GET" && r.URL.Host == "localhost" && r.URL.Path == "/download" {
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "Hello World!")
			return
		}
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	client := newTestClient(handler)
	rc, meta, err := client.Get(context.Background(), "bucket", "key.txt")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	defer rc.Close()

	if meta.Size != 12 {
		t.Errorf("Expected size 12, got %d", meta.Size)
	}

	body, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("Failed to read body: %v", err)
	}
	if string(body) != "Hello World!" {
		t.Errorf("Expected body 'Hello World!', got %q", string(body))
	}
}

func TestClient_Get_NotFound(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	client := newTestClient(handler)
	_, _, err := client.Get(context.Background(), "bucket", "nonexistent.txt")
	if !omnistore.Is(err, omnistore.ErrNotFound) {
		t.Errorf("Expected ErrNotFound, got %v", err)
	}
}

func TestClient_Delete(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" && strings.Contains(r.URL.Path, "/root:/bucket/key.txt") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	client := newTestClient(handler)
	err := client.Delete(context.Background(), "bucket", "key.txt")
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
}

func TestClient_Delete_NotFound(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	client := newTestClient(handler)
	err := client.Delete(context.Background(), "bucket", "nonexistent.txt")
	if !omnistore.Is(err, omnistore.ErrNotFound) {
		t.Errorf("Expected ErrNotFound, got %v", err)
	}
}

func TestClient_Stat(t *testing.T) {
	modTime := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(DriveItem{
			ID:                   "xyz",
			Name:                 "file.txt",
			Size:                 99,
			LastModifiedDateTime: modTime,
			ETag:                 "abc",
			File: &struct {
				MimeType string `json:"mimeType"`
				Hashes   struct {
					Sha1Hash string `json:"sha1Hash"`
				} `json:"hashes"`
			}{MimeType: "application/pdf"},
		})
	})

	client := newTestClient(handler)
	meta, err := client.Stat(context.Background(), "bucket", "file.txt")
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}

	if meta.Size != 99 {
		t.Errorf("Expected size 99, got %d", meta.Size)
	}
	if meta.ContentType != "application/pdf" {
		t.Errorf("Expected content type 'application/pdf', got %q", meta.ContentType)
	}
	if !meta.LastModified.Equal(modTime) {
		t.Errorf("Expected mod time %v, got %v", modTime, meta.LastModified)
	}
	if meta.ETag != "abc" {
		t.Errorf("Expected ETag 'abc', got %q", meta.ETag)
	}
	if meta.Custom["onedrive_id"] != "xyz" {
		t.Errorf("Expected onedrive_id 'xyz', got %q", meta.Custom["onedrive_id"])
	}
}

func TestClient_List(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/root:/docs:/children") {
			http.Error(w, "Bad path", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(DriveItemsResponse{
			Value: []DriveItem{
				{Name: "file1.txt", Size: 10},
				{Name: "prefix-file2.txt", Size: 20},
				{Name: "file3.txt", Size: 30},
			},
		})
	})

	client := newTestClient(handler)

	// Test list with prefix
	opts := &omnistore.ListOptions{Prefix: "prefix-"}
	metas, err := client.List(context.Background(), "docs", opts)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}

	if len(metas.Objects) != 1 {
		t.Fatalf("Expected 1 file, got %d", len(metas.Objects))
	}
	if metas.Objects[0].Key != "prefix-file2.txt" {
		t.Errorf("Expected key 'prefix-file2.txt', got %q", metas.Objects[0].Key)
	}
	if metas.Objects[0].Size != 20 {
		t.Errorf("Expected size 20, got %d", metas.Objects[0].Size)
	}
}

func TestClient_Copy(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Stat for source
		if r.Method == "GET" && strings.Contains(r.URL.Path, "/root:/src/source.txt") {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(DriveItem{ID: "src-id", Size: 50})
			return
		}
		// Stat for dest parent
		if r.Method == "GET" && strings.Contains(r.URL.Path, "/root:/dst") {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(DriveItem{ID: "dst-parent-id"})
			return
		}
		// Copy call
		if r.Method == "POST" && strings.Contains(r.URL.Path, "/items/src-id/copy") {
			w.WriteHeader(http.StatusAccepted)
			// The real API returns a monitor URL in the Location header.
			// We don't need to mock it for this test.
			return
		}
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	client := newTestClient(handler)
	meta, err := client.Copy(context.Background(), "src", "source.txt", "dst", "dest.txt")
	if err != nil {
		t.Fatalf("Copy failed: %v", err)
	}

	if meta.Size != 50 {
		t.Errorf("Expected copied size to be 50, got %d", meta.Size)
	}
}

func TestClient_UnsupportedOperations(t *testing.T) {
	client := &Client{}
	ctx := context.Background()

	_, err := client.MultipartUpload(ctx, "b", "k", nil)
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for MultipartUpload, got %v", err)
	}

	_, err = client.PresignGet(ctx, "b", "k", nil)
	if !omnistore.Is(err, ErrUnsupported) {
		t.Errorf("Expected ErrUnsupported for PresignGet, got %v", err)
	}
}

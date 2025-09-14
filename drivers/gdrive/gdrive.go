// Package gdrive provides a Google Drive implementation of the omnistore Client interface.
package gdrive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

var (
	// ErrUnsupported indicates that the operation is not supported by the Google Drive driver
	ErrUnsupported = errors.New("operation not supported by Google Drive driver")
)

func init() {
	omnistore.Register(&Driver{})
}

// Driver implements the omnistore.Driver interface for Google Drive storage.
type Driver struct{}

// Name returns the name of the Google Drive driver.
func (d *Driver) Name() string {
	return "gdrive"
}

// Config holds the configuration for the Google Drive client.
type Config struct {
	// FolderID is the Google Drive folder ID to use as the root "bucket"
	FolderID string

	// AccessToken is the OAuth2 access token for Google Drive API
	AccessToken string

	// RefreshToken is the optional OAuth2 refresh token
	RefreshToken string

	// ClientID and ClientSecret for token refresh (optional)
	ClientID     string
	ClientSecret string

	// BaseURL for Google Drive API (defaults to standard API endpoint)
	BaseURL string

	// Common configuration
	Common omnistore.CommonConfig
}

// Client implements the omnistore.Client interface for Google Drive.
type Client struct {
	config     *Config
	httpClient *http.Client
	baseURL    string
}

// Open creates a new Google Drive client with the given configuration.
func (d *Driver) Open(ctx context.Context, cfg interface{}) (omnistore.Client, error) {
	config, ok := cfg.(*Config)
	if !ok {
		// Try to convert from map if it's a parsed DSN
		if cfgMap, ok := cfg.(map[string]string); ok {
			config = &Config{}
			if folderID, exists := cfgMap["folder_id"]; exists {
				config.FolderID = folderID
			} else if path, exists := cfgMap["path"]; exists {
				// Extract folder ID from path if provided as path component
				config.FolderID = strings.TrimPrefix(path, "/")
			} else {
				return nil, &omnistore.Error{
					Op:  "Open",
					Err: fmt.Errorf("gdrive driver requires 'folder_id' configuration"),
				}
			}

			if accessToken, exists := cfgMap["access_token"]; exists {
				config.AccessToken = accessToken
			} else {
				return nil, &omnistore.Error{
					Op:  "Open",
					Err: fmt.Errorf("gdrive driver requires 'access_token' configuration"),
				}
			}

			if refreshToken, exists := cfgMap["refresh_token"]; exists {
				config.RefreshToken = refreshToken
			}

			if clientID, exists := cfgMap["client_id"]; exists {
				config.ClientID = clientID
			}

			if clientSecret, exists := cfgMap["client_secret"]; exists {
				config.ClientSecret = clientSecret
			}

			if baseURL, exists := cfgMap["base_url"]; exists {
				config.BaseURL = baseURL
			}
		} else {
			return nil, &omnistore.Error{
				Op:  "Open",
				Err: fmt.Errorf("gdrive driver expects *Config or map[string]string, got %T", cfg),
			}
		}
	}

	if config.FolderID == "" {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("gdrive driver requires non-empty FolderID"),
		}
	}

	if config.AccessToken == "" {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("gdrive driver requires non-empty AccessToken"),
		}
	}

	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://www.googleapis.com/drive/v3"
	}

	httpClient := &http.Client{
		Timeout: 30 * time.Second,
	}

	client := &Client{
		config:     config,
		httpClient: httpClient,
		baseURL:    baseURL,
	}

	return client, nil
}

// DriveFile represents a Google Drive file metadata
type DriveFile struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Size         string   `json:"size,omitempty"`
	MimeType     string   `json:"mimeType"`
	Parents      []string `json:"parents,omitempty"`
	ModifiedTime string   `json:"modifiedTime"`
	MD5Checksum  string   `json:"md5Checksum,omitempty"`
}

// DriveFilesResponse represents the response from Google Drive files.list API
type DriveFilesResponse struct {
	Files         []DriveFile `json:"files"`
	NextPageToken string      `json:"nextPageToken,omitempty"`
}

// makeRequest makes an HTTP request to the Google Drive API
func (c *Client) makeRequest(ctx context.Context, method, endpoint string, body io.Reader) (*http.Response, error) {
	url := c.baseURL + endpoint
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.AccessToken)
	req.Header.Set("User-Agent", "omnistore-gdrive/1.0")

	if body != nil && method != "GET" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	return resp, nil
}

// makeUploadRequest makes a multipart upload request to Google Drive API
func (c *Client) makeUploadRequest(ctx context.Context, method, endpoint string, metadata map[string]interface{}, data io.Reader) (*http.Response, error) {
	url := "https://www.googleapis.com/upload/drive/v3" + endpoint

	// Create multipart body
	var body bytes.Buffer
	boundary := "omnistore_gdrive_boundary"

	// Write metadata part
	body.WriteString("--" + boundary + "\r\n")
	body.WriteString("Content-Type: application/json; charset=UTF-8\r\n\r\n")
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal metadata: %w", err)
	}
	body.Write(metadataJSON)
	body.WriteString("\r\n")

	// Write file data part
	body.WriteString("--" + boundary + "\r\n")
	body.WriteString("Content-Type: application/octet-stream\r\n\r\n")

	// Copy data to body
	if data != nil {
		_, err = io.Copy(&body, data)
		if err != nil {
			return nil, fmt.Errorf("failed to copy data: %w", err)
		}
	}

	body.WriteString("\r\n--" + boundary + "--\r\n")

	req, err := http.NewRequestWithContext(ctx, method, url, &body)
	if err != nil {
		return nil, fmt.Errorf("failed to create upload request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.AccessToken)
	req.Header.Set("Content-Type", "multipart/related; boundary="+boundary)
	req.Header.Set("User-Agent", "omnistore-gdrive/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload request failed: %w", err)
	}

	return resp, nil
}

// cleanKey cleans and validates the object key
func (c *Client) cleanKey(key string) (string, error) {
	return omnistore.CleanKey(key)
}

// Put uploads an object to Google Drive
func (c *Client) Put(ctx context.Context, bucket, key string, data io.Reader, opts *omnistore.PutOptions) (*omnistore.ObjectMeta, error) {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    key,
			Err:    err,
		}
	}

	// Validate bucket (folder ID)
	if bucket != c.config.FolderID {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("invalid folder ID %q, expected %q", bucket, c.config.FolderID),
		}
	}

	// Check if file already exists
	existing, err := c.findFileByName(ctx, cleanedKey, bucket)
	if err == nil && existing != nil && opts != nil && opts.IfNoneMatch {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrAlreadyExists,
		}
	}

	// Prepare metadata
	metadata := map[string]interface{}{
		"name":    cleanedKey,
		"parents": []string{bucket},
	}

	// Set content type if provided
	if opts != nil && opts.ContentType != "" {
		metadata["mimeType"] = opts.ContentType
	}

	var endpoint string
	var method string

	if existing != nil {
		// Update existing file
		endpoint = "/files/" + existing.ID + "?uploadType=multipart"
		method = "PATCH"
	} else {
		// Create new file
		endpoint = "/files?uploadType=multipart"
		method = "POST"
	}

	resp, err := c.makeUploadRequest(ctx, method, endpoint, metadata, data)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	var file DriveFile
	if err := json.NewDecoder(resp.Body).Decode(&file); err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("failed to decode response: %w", err),
		}
	}

	return c.driveFileToObjectMeta(&file), nil
}

// Get retrieves an object from Google Drive
func (c *Client) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *omnistore.ObjectMeta, error) {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    key,
			Err:    err,
		}
	}

	// Validate bucket (folder ID)
	if bucket != c.config.FolderID {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("invalid folder ID %q, expected %q", bucket, c.config.FolderID),
		}
	}

	// Find file by name
	file, err := c.findFileByName(ctx, cleanedKey, bucket)
	if err != nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	if file == nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrNotFound,
		}
	}

	// Download file content
	resp, err := c.makeRequest(ctx, "GET", "/files/"+file.ID+"?alt=media", nil)
	if err != nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	meta := c.driveFileToObjectMeta(file)
	return resp.Body, meta, nil
}

// Delete removes an object from Google Drive
func (c *Client) Delete(ctx context.Context, bucket, key string) error {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    key,
			Err:    err,
		}
	}

	// Validate bucket (folder ID)
	if bucket != c.config.FolderID {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("invalid folder ID %q, expected %q", bucket, c.config.FolderID),
		}
	}

	// Find file by name
	file, err := c.findFileByName(ctx, cleanedKey, bucket)
	if err != nil {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	if file == nil {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrNotFound,
		}
	}

	// Delete file
	resp, err := c.makeRequest(ctx, "DELETE", "/files/"+file.ID, nil)
	if err != nil {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	return nil
}

// Stat returns metadata for an object without downloading its content
func (c *Client) Stat(ctx context.Context, bucket, key string) (*omnistore.ObjectMeta, error) {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    key,
			Err:    err,
		}
	}

	// Validate bucket (folder ID)
	if bucket != c.config.FolderID {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("invalid folder ID %q, expected %q", bucket, c.config.FolderID),
		}
	}

	// Find file by name
	file, err := c.findFileByName(ctx, cleanedKey, bucket)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	if file == nil {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrNotFound,
		}
	}

	return c.driveFileToObjectMeta(file), nil
}

// List returns objects in a bucket that match the given options
func (c *Client) List(ctx context.Context, bucket string, opts *omnistore.ListOptions) (*omnistore.ListPage, error) {
	// Validate bucket (folder ID)
	if bucket != c.config.FolderID {
		return nil, &omnistore.Error{
			Op:     "List",
			Bucket: bucket,
			Err:    fmt.Errorf("invalid folder ID %q, expected %q", bucket, c.config.FolderID),
		}
	}

	// Build query
	query := fmt.Sprintf("'%s' in parents and trashed=false", bucket)

	// Add prefix filter if specified
	if opts != nil && opts.Prefix != "" {
		// Use name contains for prefix matching (Drive doesn't have startsWith in API)
		query += fmt.Sprintf(" and name contains '%s'", strings.ReplaceAll(opts.Prefix, "'", "\\'"))
	}

	endpoint := "/files"
	params := url.Values{}
	params.Add("q", query)
	params.Add("fields", "files(id,name,size,mimeType,modifiedTime,md5Checksum),nextPageToken")

	if opts != nil && opts.PageSize > 0 {
		params.Add("pageSize", fmt.Sprintf("%d", opts.PageSize))
	}

	if opts != nil && opts.Cursor != "" {
		params.Set("pageToken", opts.Cursor)
	}

	url := endpoint + "?" + params.Encode()
	resp, err := c.makeRequest(ctx, "GET", url, nil)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "List",
			Bucket: bucket,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{
			Op:     "List",
			Bucket: bucket,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	var response DriveFilesResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, &omnistore.Error{
			Op:     "List",
			Bucket: bucket,
			Err:    fmt.Errorf("failed to decode response: %w", err),
		}
	}

	page := &omnistore.ListPage{
		Objects:    []*omnistore.ObjectMeta{},
		NextCursor: response.NextPageToken,
	}

	// Filter files by prefix if specified, as 'contains' is not a perfect match for 'startsWith'
	for _, file := range response.Files {
		if opts == nil || opts.Prefix == "" || strings.HasPrefix(file.Name, opts.Prefix) {
			page.Objects = append(page.Objects, c.driveFileToObjectMeta(&file))
		}
	}

	return page, nil
}

// Copy creates a copy of an object from source to destination
func (c *Client) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*omnistore.ObjectMeta, error) {
	cleanedSrcKey, err := c.cleanKey(srcKey)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    srcKey,
			Err:    err,
		}
	}

	cleanedDstKey, err := c.cleanKey(dstKey)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    dstKey,
			Err:    err,
		}
	}

	// Validate buckets (folder IDs)
	if srcBucket != c.config.FolderID {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    cleanedSrcKey,
			Err:    fmt.Errorf("invalid source folder ID %q, expected %q", srcBucket, c.config.FolderID),
		}
	}

	if dstBucket != c.config.FolderID {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    fmt.Errorf("invalid destination folder ID %q, expected %q", dstBucket, c.config.FolderID),
		}
	}

	// Find source file
	srcFile, err := c.findFileByName(ctx, cleanedSrcKey, srcBucket)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    cleanedSrcKey,
			Err:    err,
		}
	}
	if srcFile == nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    cleanedSrcKey,
			Err:    omnistore.ErrNotFound,
		}
	}

	// Copy file
	metadata := map[string]interface{}{
		"name":    cleanedDstKey,
		"parents": []string{dstBucket},
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    fmt.Errorf("failed to marshal metadata: %w", err),
		}
	}

	resp, err := c.makeRequest(ctx, "POST", "/files/"+srcFile.ID+"/copy", bytes.NewReader(metadataJSON))
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	var newFile DriveFile
	if err := json.NewDecoder(resp.Body).Decode(&newFile); err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    fmt.Errorf("failed to decode response: %w", err),
		}
	}

	return c.driveFileToObjectMeta(&newFile), nil
}

// findFileByName finds a file by name in the specified folder
func (c *Client) findFileByName(ctx context.Context, name, folderID string) (*DriveFile, error) {
	query := fmt.Sprintf("'%s' in parents and name='%s' and trashed=false", folderID, strings.ReplaceAll(name, "'", "\\'"))
	endpoint := "/files"
	params := url.Values{}
	params.Add("q", query)
	params.Add("fields", "files(id,name,size,mimeType,modifiedTime,md5Checksum)")

	url := endpoint + "?" + params.Encode()
	resp, err := c.makeRequest(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var response DriveFilesResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(response.Files) == 0 {
		return nil, nil
	}

	return &response.Files[0], nil
}

// driveFileToObjectMeta converts a DriveFile to ObjectMeta
func (c *Client) driveFileToObjectMeta(file *DriveFile) *omnistore.ObjectMeta {
	meta := &omnistore.ObjectMeta{
		ContentType: file.MimeType,
		ETag:        file.MD5Checksum,
		Custom:      make(map[string]interface{}),
	}

	// Parse size
	if file.Size != "" {
		if size, err := fmt.Sscanf(file.Size, "%d", &meta.Size); err == nil && size == 1 {
			// Size parsed successfully
		}
	}

	// Parse modified time
	if file.ModifiedTime != "" {
		if modTime, err := time.Parse(time.RFC3339, file.ModifiedTime); err == nil {
			meta.LastModified = modTime
		}
	}

	// Add Drive-specific metadata
	meta.Key = file.Name
	meta.Custom["gdrive_id"] = file.ID

	return meta
}

// Caps returns the capabilities of the Google Drive driver.
func (c *Client) Caps() omnistore.Capabilities {
	return omnistore.Capabilities{
		Presign:        false, // Not supported.
		Multipart:      false, // Resumable uploads exist but are not the same as S3 multipart.
		ServerSideCopy: true,  // Supported via files.copy.
		Metadata:       false, // No arbitrary key-value metadata.
	}
}

// Unsupported operations - Google Drive doesn't support presigned URLs easily

func (c *Client) MultipartUpload(ctx context.Context, bucket, key string, opts *omnistore.PutOptions) (string, error) {
	return "", &omnistore.Error{
		Op:     "MultipartUpload",
		Bucket: bucket,
		Key:    key,
		Err:    ErrUnsupported,
	}
}

func (c *Client) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	return "", &omnistore.Error{
		Op:     "MultipartUploadPart",
		Bucket: bucket,
		Key:    key,
		Err:    ErrUnsupported,
	}
}

func (c *Client) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*omnistore.ObjectMeta, error) {
	return nil, &omnistore.Error{
		Op:     "MultipartComplete",
		Bucket: bucket,
		Key:    key,
		Err:    ErrUnsupported,
	}
}

func (c *Client) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	return &omnistore.Error{
		Op:     "MultipartAbort",
		Bucket: bucket,
		Key:    key,
		Err:    ErrUnsupported,
	}
}

func (c *Client) PresignGet(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return nil, &omnistore.Error{
		Op:     "PresignGet",
		Bucket: bucket,
		Key:    key,
		Err:    ErrUnsupported,
	}
}

func (c *Client) PresignPut(ctx context.Context, bucket, key string, opts *omnistore.PresignOptions) (*url.URL, error) {
	return nil, &omnistore.Error{
		Op:     "PresignPut",
		Bucket: bucket,
		Key:    key,
		Err:    ErrUnsupported,
	}
}

// Package dropbox provides a Dropbox implementation of the omnistore Client interface.
package dropbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

var (
	// ErrUnsupported indicates that the operation is not supported by the Dropbox driver
	ErrUnsupported = errors.New("operation not supported by Dropbox driver")
)

func init() {
	omnistore.Register(&Driver{})
}

// Driver implements the omnistore.Driver interface for Dropbox storage.
type Driver struct{}

// Name returns the name of the Dropbox driver.
func (d *Driver) Name() string {
	return "dropbox"
}

// Config holds the configuration for the Dropbox client.
type Config struct {
	// AccessToken is the OAuth2 access token for Dropbox API
	AccessToken string

	// BaseURL for Dropbox API (defaults to standard API endpoint)
	BaseURL string

	// Common configuration
	Common omnistore.CommonConfig
}

// Client implements the omnistore.Client interface for Dropbox.
type Client struct {
	config     *Config
	httpClient *http.Client
	baseURL    string
}

// Open creates a new Dropbox client with the given configuration.
func (d *Driver) Open(ctx context.Context, cfg interface{}) (omnistore.Client, error) {
	config, ok := cfg.(*Config)
	if !ok {
		// Try to convert from map if it's a parsed DSN
		if cfgMap, ok := cfg.(map[string]string); ok {
			config = &Config{}
			if accessToken, exists := cfgMap["access_token"]; exists {
				config.AccessToken = accessToken
			} else {
				return nil, &omnistore.Error{
					Op:  "Open",
					Err: fmt.Errorf("dropbox driver requires 'access_token' configuration"),
				}
			}

			if baseURL, exists := cfgMap["base_url"]; exists {
				config.BaseURL = baseURL
			}
		} else {
			return nil, &omnistore.Error{
				Op:  "Open",
				Err: fmt.Errorf("dropbox driver expects *Config or map[string]string, got %T", cfg),
			}
		}
	}

	if config.AccessToken == "" {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("dropbox driver requires non-empty AccessToken"),
		}
	}

	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://api.dropboxapi.com/2"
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

// DropboxMetadata represents Dropbox file metadata
type DropboxMetadata struct {
	Tag            string    `json:".tag"`
	Name           string    `json:"name"`
	PathLower      string    `json:"path_lower"`
	PathDisplay    string    `json:"path_display"`
	ID             string    `json:"id"`
	ClientModified time.Time `json:"client_modified"`
	ServerModified time.Time `json:"server_modified"`
	Rev            string    `json:"rev"`
	Size           int64     `json:"size"`
	ContentHash    string    `json:"content_hash"`
}

// DropboxListResponse represents the response from Dropbox files/list_folder API
type DropboxListResponse struct {
	Entries []DropboxMetadata `json:"entries"`
	Cursor  string            `json:"cursor"`
	HasMore bool              `json:"has_more"`
}

// makeRequest makes an HTTP request to the Dropbox API
func (c *Client) makeRequest(ctx context.Context, method, endpoint string, body io.Reader, headers map[string]string) (*http.Response, error) {
	url := c.baseURL + endpoint
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.AccessToken)
	req.Header.Set("User-Agent", "omnistore-dropbox/1.0")

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	return resp, nil
}

// cleanKey cleans and validates the object key
func (c *Client) cleanKey(key string) (string, error) {
	return omnistore.CleanKey(key)
}

// getDropboxPath returns the Dropbox path for a given bucket and key
func (c *Client) getDropboxPath(bucket, key string) string {
	// In Dropbox, the "bucket" is a folder path, and the key is the file name
	fullPath := path.Join("/", bucket, key)
	return fullPath
}

// Put uploads an object to Dropbox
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

	dropboxPath := c.getDropboxPath(bucket, cleanedKey)

	// Prepare upload parameters
	uploadParams := map[string]interface{}{
		"path": dropboxPath,
		"mode": "overwrite",
	}

	// Handle IfNoneMatch option
	if opts != nil && opts.IfNoneMatch {
		uploadParams["mode"] = "add"
	}

	uploadParamsJSON, err := json.Marshal(uploadParams)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("failed to marshal upload params: %w", err),
		}
	}

	headers := map[string]string{
		"Content-Type":          "application/octet-stream",
		"Dropbox-API-Arg":       string(uploadParamsJSON),
		"Dropbox-API-Path-Root": `{"root": "auto"}`,
	}

	resp, err := c.makeRequest(ctx, "POST", "/files/upload", data, headers)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrAlreadyExists,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	var metadata DropboxMetadata
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return nil, &omnistore.Error{
			Op:     "Put",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("failed to decode response: %w", err),
		}
	}

	return c.dropboxMetaToObjectMeta(&metadata, cleanedKey), nil
}

// Get retrieves an object from Dropbox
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

	dropboxPath := c.getDropboxPath(bucket, cleanedKey)

	downloadParams := map[string]string{
		"path": dropboxPath,
	}

	downloadParamsJSON, err := json.Marshal(downloadParams)
	if err != nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("failed to marshal download params: %w", err),
		}
	}

	headers := map[string]string{
		"Dropbox-API-Arg": string(downloadParamsJSON),
	}

	resp, err := c.makeRequest(ctx, "POST", "/files/download", nil, headers)
	if err != nil {
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}

	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrNotFound,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, nil, &omnistore.Error{
			Op:     "Get",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	// Extract metadata from the Dropbox-API-Result header
	metadataHeader := resp.Header.Get("Dropbox-API-Result")
	var metadata DropboxMetadata
	if metadataHeader != "" {
		if err := json.Unmarshal([]byte(metadataHeader), &metadata); err == nil {
			objectMeta := c.dropboxMetaToObjectMeta(&metadata, cleanedKey)
			return resp.Body, objectMeta, nil
		}
	}

	// Fallback metadata if header parsing fails
	objectMeta := &omnistore.ObjectMeta{
		Size:   resp.ContentLength,
		Custom: map[string]interface{}{"key": cleanedKey},
	}

	return resp.Body, objectMeta, nil
}

// Delete removes an object from Dropbox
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

	dropboxPath := c.getDropboxPath(bucket, cleanedKey)

	deleteParams := map[string]string{
		"path": dropboxPath,
	}

	deleteParamsJSON, err := json.Marshal(deleteParams)
	if err != nil {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("failed to marshal delete params: %w", err),
		}
	}

	headers := map[string]string{
		"Content-Type":    "application/json",
		"Dropbox-API-Arg": string(deleteParamsJSON),
	}

	resp, err := c.makeRequest(ctx, "POST", "/files/delete_v2", bytes.NewReader(deleteParamsJSON), headers)
	if err != nil {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return &omnistore.Error{
			Op:     "Delete",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrNotFound,
		}
	}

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

// Stat returns metadata for an object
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

	dropboxPath := c.getDropboxPath(bucket, cleanedKey)

	getMetadataParams := map[string]string{
		"path": dropboxPath,
	}

	getMetadataParamsJSON, err := json.Marshal(getMetadataParams)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("failed to marshal get metadata params: %w", err),
		}
	}

	headers := map[string]string{
		"Content-Type": "application/json",
	}

	resp, err := c.makeRequest(ctx, "POST", "/files/get_metadata", bytes.NewReader(getMetadataParamsJSON), headers)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    omnistore.ErrNotFound,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	var metadata DropboxMetadata
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return nil, &omnistore.Error{
			Op:     "Stat",
			Bucket: bucket,
			Key:    cleanedKey,
			Err:    fmt.Errorf("failed to decode response: %w", err),
		}
	}

	return c.dropboxMetaToObjectMeta(&metadata, cleanedKey), nil
}

// List returns objects in a bucket that match the given options
func (c *Client) List(ctx context.Context, bucket string, opts *omnistore.ListOptions) (*omnistore.ListPage, error) {
	dropboxPath := c.getDropboxPath(bucket, "")

	listParams := map[string]interface{}{
		"path": dropboxPath,
	}

	if opts != nil && opts.PageSize > 0 {
		listParams["limit"] = opts.PageSize
	}

	listParamsJSON, err := json.Marshal(listParams)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "List",
			Bucket: bucket,
			Err:    fmt.Errorf("failed to marshal list params: %w", err),
		}
	}

	headers := map[string]string{
		"Content-Type": "application/json",
	}

	resp, err := c.makeRequest(ctx, "POST", "/files/list_folder", bytes.NewReader(listParamsJSON), headers)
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

	var listResponse DropboxListResponse
	if err := json.NewDecoder(resp.Body).Decode(&listResponse); err != nil {
		return nil, &omnistore.Error{
			Op:     "List",
			Bucket: bucket,
			Err:    fmt.Errorf("failed to decode response: %w", err),
		}
	}

	var objects []*omnistore.ObjectMeta
	for _, entry := range listResponse.Entries {
		// Filter by prefix if specified
		if opts != nil && opts.Prefix != "" {
			if !strings.HasPrefix(entry.Name, opts.Prefix) {
				continue
			}
		}

		// Only include files, not folders
		if entry.Tag == "file" {
			objects = append(objects, c.dropboxMetaToObjectMeta(&entry, entry.Name))
		}
	}

	nextCursor := ""
	if listResponse.HasMore {
		nextCursor = listResponse.Cursor
	}

	return &omnistore.ListPage{
		Objects:    objects,
		NextCursor: nextCursor,
	}, nil
}

// Copy creates a copy of an object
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

	srcPath := c.getDropboxPath(srcBucket, cleanedSrcKey)
	dstPath := c.getDropboxPath(dstBucket, cleanedDstKey)

	copyParams := map[string]string{
		"from_path": srcPath,
		"to_path":   dstPath,
	}

	copyParamsJSON, err := json.Marshal(copyParams)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    fmt.Errorf("failed to marshal copy params: %w", err),
		}
	}

	headers := map[string]string{
		"Content-Type": "application/json",
	}

	resp, err := c.makeRequest(ctx, "POST", "/files/copy_v2", bytes.NewReader(copyParamsJSON), headers)
	if err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    err,
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: srcBucket,
			Key:    cleanedSrcKey,
			Err:    omnistore.ErrNotFound,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes)),
		}
	}

	var metadata DropboxMetadata
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return nil, &omnistore.Error{
			Op:     "Copy",
			Bucket: dstBucket,
			Key:    cleanedDstKey,
			Err:    fmt.Errorf("failed to decode response: %w", err),
		}
	}

	return c.dropboxMetaToObjectMeta(&metadata, cleanedDstKey), nil
}

// dropboxMetaToObjectMeta converts a DropboxMetadata to ObjectMeta
func (c *Client) dropboxMetaToObjectMeta(meta *DropboxMetadata, key string) *omnistore.ObjectMeta {
	objectMeta := &omnistore.ObjectMeta{
		Size:         meta.Size,
		LastModified: meta.ServerModified,
		ETag:         meta.Rev,
		Custom: map[string]interface{}{
			"key":          key,
			"dropbox_id":   meta.ID,
			"content_hash": meta.ContentHash,
			"path_display": meta.PathDisplay,
			"path_lower":   meta.PathLower,
		},
	}

	return objectMeta
}

// Caps returns the capabilities of the Dropbox driver.
func (c *Client) Caps() omnistore.Capabilities {
	return omnistore.Capabilities{
		Presign:        false, // Not supported
		Multipart:      false, // Simple uploads only
		ServerSideCopy: true,  // Supported via copy API
		Metadata:       false, // No arbitrary key-value metadata
	}
}

// Unsupported operations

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

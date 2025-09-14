package onedrive

// Package onedrive provides a Microsoft OneDrive implementation of the omnistore Client interface.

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
	"strconv"
	"strings"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
)

var (
	// ErrUnsupported indicates that the operation is not supported by the OneDrive driver.
	ErrUnsupported = errors.New("operation not supported by OneDrive driver")
)

func init() {
	omnistore.Register(&Driver{})
}

// Driver implements the omnistore.Driver interface for OneDrive storage.
type Driver struct{}

// Name returns the name of the OneDrive driver.
func (d *Driver) Name() string {
	return "onedrive"
}

// Config holds the configuration for the OneDrive client.
type Config struct {
	// AccessToken is the OAuth2 access token for Microsoft Graph API.
	AccessToken string

	// DriveID is the ID of the OneDrive drive to use.
	// If empty, the user's default drive ('/me/drive') is used.
	DriveID string

	// BaseURL for Microsoft Graph API (defaults to standard API endpoint).
	BaseURL string

	// Common configuration.
	Common omnistore.CommonConfig
}

// Client implements the omnistore.Client interface for OneDrive.
type Client struct {
	config      *Config
	httpClient  *http.Client
	baseURL     string
	drivePrefix string
}

// Open creates a new OneDrive client with the given configuration.
func (d *Driver) Open(ctx context.Context, cfg interface{}) (omnistore.Client, error) {
	config, ok := cfg.(*Config)
	if !ok {
		// Try to convert from map if it's a parsed DSN.
		if cfgMap, ok := cfg.(map[string]string); ok {
			config = &Config{}
			if accessToken, exists := cfgMap["access_token"]; exists {
				config.AccessToken = accessToken
			} else {
				return nil, &omnistore.Error{
					Op:  "Open",
					Err: fmt.Errorf("onedrive driver requires 'access_token' configuration"),
				}
			}

			if driveID, exists := cfgMap["drive_id"]; exists {
				config.DriveID = driveID
			}

			if baseURL, exists := cfgMap["base_url"]; exists {
				config.BaseURL = baseURL
			}
		} else {
			return nil, &omnistore.Error{
				Op:  "Open",
				Err: fmt.Errorf("onedrive driver expects *Config or map[string]string, got %T", cfg),
			}
		}
	}

	if config.AccessToken == "" {
		return nil, &omnistore.Error{
			Op:  "Open",
			Err: fmt.Errorf("onedrive driver requires non-empty AccessToken"),
		}
	}

	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "https://graph.microsoft.com/v1.0"
	}

	drivePrefix := "/me/drive"
	if config.DriveID != "" {
		drivePrefix = "/drives/" + config.DriveID
	}

	httpClient := &http.Client{
		Timeout: 30 * time.Second,
	}

	client := &Client{
		config:      config,
		httpClient:  httpClient,
		baseURL:     baseURL,
		drivePrefix: drivePrefix,
	}

	return client, nil
}

// DriveItem represents a file or folder in OneDrive.
type DriveItem struct {
	ID                   string    `json:"id"`
	Name                 string    `json:"name"`
	Size                 int64     `json:"size"`
	LastModifiedDateTime time.Time `json:"lastModifiedDateTime"`
	ETag                 string    `json:"eTag"`
	File                 *struct {
		MimeType string `json:"mimeType"`
		Hashes   struct {
			Sha1Hash string `json:"sha1Hash"`
		} `json:"hashes"`
	} `json:"file,omitempty"`
	DownloadURL string `json:"@microsoft.graph.downloadUrl,omitempty"`
}

// DriveItemsResponse represents a collection of DriveItems.
type DriveItemsResponse struct {
	Value    []DriveItem `json:"value"`
	NextLink string      `json:"@odata.nextLink,omitempty"`
}

// makeRequest makes an HTTP request to the Microsoft Graph API.
func (c *Client) makeRequest(ctx context.Context, method, endpoint string, body io.Reader, headers map[string]string) (*http.Response, error) {
	url := c.baseURL + endpoint
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.AccessToken)
	req.Header.Set("User-Agent", "omnistore-onedrive/1.0")

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	return resp, nil
}

// cleanKey cleans and validates the object key.
func (c *Client) cleanKey(key string) (string, error) {
	return omnistore.CleanKey(key)
}

// getItemPath returns the API path for a given bucket and key.
func (c *Client) getItemPath(bucket, key string) string {
	// In OneDrive, the "bucket" is the root folder, and the key is the path.
	// We treat the bucket as a prefix inside the drive's root.
	fullPath := path.Join(bucket, key)
	if fullPath == "." || fullPath == "/" {
		return fmt.Sprintf("%s/root", c.drivePrefix)
	}
	return fmt.Sprintf("%s/root:/%s", c.drivePrefix, url.PathEscape(fullPath))
}

// Put uploads an object to OneDrive.
func (c *Client) Put(ctx context.Context, bucket, key string, data io.Reader, opts *omnistore.PutOptions) (*omnistore.ObjectMeta, error) {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return nil, &omnistore.Error{Op: "Put", Bucket: bucket, Key: key, Err: err}
	}

	// Simple upload for files < 4MB. For larger files, an upload session is needed.
	// This implementation uses the simple upload method.
	endpoint := c.getItemPath(bucket, cleanedKey) + ":/content"

	headers := make(map[string]string)
	if opts != nil && opts.ContentType != "" {
		headers["Content-Type"] = opts.ContentType
	} else {
		headers["Content-Type"] = "application/octet-stream"
	}

	// IfNoneMatch is handled via @microsoft.graph.conflictBehavior=fail
	if opts != nil && opts.IfNoneMatch {
		endpoint += "?@microsoft.graph.conflictBehavior=fail"
	}

	resp, err := c.makeRequest(ctx, "PUT", endpoint, data, headers)
	if err != nil {
		return nil, &omnistore.Error{Op: "Put", Bucket: bucket, Key: cleanedKey, Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		return nil, &omnistore.Error{Op: "Put", Bucket: bucket, Key: cleanedKey, Err: omnistore.ErrAlreadyExists}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{Op: "Put", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))}
	}

	var item DriveItem
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		return nil, &omnistore.Error{Op: "Put", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("failed to decode response: %w", err)}
	}

	return c.driveItemToObjectMeta(&item, cleanedKey), nil
}

// Get retrieves an object from OneDrive.
func (c *Client) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *omnistore.ObjectMeta, error) {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return nil, nil, &omnistore.Error{Op: "Get", Bucket: bucket, Key: key, Err: err}
	}

	// First, get metadata to ensure it exists and get the download URL.
	meta, err := c.Stat(ctx, bucket, cleanedKey)
	if err != nil {
		return nil, nil, err // Stat already wraps the error.
	}

	downloadURLVal, ok := meta.Custom["downloadURL"]
	if !ok || downloadURLVal == "" {
		return nil, nil, &omnistore.Error{Op: "Get", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("no download URL available for the item")}
	}
	downloadURL, ok := downloadURLVal.(string)
	if !ok {
		return nil, nil, &omnistore.Error{Op: "Get", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("no download URL available for the item")}
	}

	// Use the pre-authenticated download URL.
	req, err := http.NewRequestWithContext(ctx, "GET", downloadURL, nil)
	if err != nil {
		return nil, nil, &omnistore.Error{Op: "Get", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("failed to create download request: %w", err)}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, &omnistore.Error{Op: "Get", Bucket: bucket, Key: cleanedKey, Err: err}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, nil, &omnistore.Error{Op: "Get", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))}
	}

	return resp.Body, meta, nil
}

// Delete removes an object from OneDrive.
func (c *Client) Delete(ctx context.Context, bucket, key string) error {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return &omnistore.Error{Op: "Delete", Bucket: bucket, Key: key, Err: err}
	}

	endpoint := c.getItemPath(bucket, cleanedKey)
	resp, err := c.makeRequest(ctx, "DELETE", endpoint, nil, nil)
	if err != nil {
		return &omnistore.Error{Op: "Delete", Bucket: bucket, Key: cleanedKey, Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return &omnistore.Error{Op: "Delete", Bucket: bucket, Key: cleanedKey, Err: omnistore.ErrNotFound}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return &omnistore.Error{Op: "Delete", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))}
	}

	return nil
}

// Stat returns metadata for an object.
func (c *Client) Stat(ctx context.Context, bucket, key string) (*omnistore.ObjectMeta, error) {
	cleanedKey, err := c.cleanKey(key)
	if err != nil {
		return nil, &omnistore.Error{Op: "Stat", Bucket: bucket, Key: key, Err: err}
	}

	endpoint := c.getItemPath(bucket, cleanedKey)
	resp, err := c.makeRequest(ctx, "GET", endpoint, nil, nil)
	if err != nil {
		return nil, &omnistore.Error{Op: "Stat", Bucket: bucket, Key: cleanedKey, Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, &omnistore.Error{Op: "Stat", Bucket: bucket, Key: cleanedKey, Err: omnistore.ErrNotFound}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, &omnistore.Error{Op: "Stat", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))}
	}

	var item DriveItem
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		return nil, &omnistore.Error{Op: "Stat", Bucket: bucket, Key: cleanedKey, Err: fmt.Errorf("failed to decode response: %w", err)}
	}

	return c.driveItemToObjectMeta(&item, cleanedKey), nil
}

// List returns objects in a bucket that match the given options.
func (c *Client) List(ctx context.Context, bucket string, opts *omnistore.ListOptions) (*omnistore.ListPage, error) {
	// The "bucket" is a folder path from the root.
	endpoint := c.getItemPath(bucket, "") + "/children"

	params := url.Values{}
	if opts != nil && opts.PageSize > 0 {
		params.Add("$top", strconv.Itoa(opts.PageSize))
	}

	var allItems []*omnistore.ObjectMeta
	nextLink := endpoint + "?" + params.Encode()

	for nextLink != "" {
		// The nextLink from Graph API is a full URL, so we need to strip the base part.
		u, err := url.Parse(nextLink)
		if err != nil {
			return nil, &omnistore.Error{Op: "List", Bucket: bucket, Err: fmt.Errorf("invalid nextLink: %w", err)}
		}
		apiPath := u.Path
		if u.RawQuery != "" {
			apiPath += "?" + u.RawQuery
		}

		resp, err := c.makeRequest(ctx, "GET", apiPath, nil, nil)
		if err != nil {
			return nil, &omnistore.Error{Op: "List", Bucket: bucket, Err: err}
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, &omnistore.Error{Op: "List", Bucket: bucket, Err: fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))}
		}

		var response DriveItemsResponse
		if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
			resp.Body.Close()
			return nil, &omnistore.Error{Op: "List", Bucket: bucket, Err: fmt.Errorf("failed to decode response: %w", err)}
		}
		resp.Body.Close()

		for _, item := range response.Value {
			// OneDrive doesn't support server-side prefix filtering on name in the same way as S3.
			// We filter client-side.
			if opts == nil || opts.Prefix == "" || strings.HasPrefix(item.Name, opts.Prefix) {
				// The key is just the item name, relative to the bucket/folder.
				allItems = append(allItems, c.driveItemToObjectMeta(&item, item.Name))
			}
		}

		nextLink = response.NextLink

		// If we are not paginating, or if we have hit the page size, break.
		if opts == nil || opts.PageSize == 0 || len(allItems) >= opts.PageSize {
			break
		}
	}

	if opts != nil && opts.PageSize > 0 && len(allItems) > opts.PageSize {
		allItems = allItems[:opts.PageSize]
	}

	return &omnistore.ListPage{
		Objects:    allItems,
		NextCursor: "", // OneDrive pagination handled internally for now
	}, nil
}

// Copy creates a copy of an object.
func (c *Client) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*omnistore.ObjectMeta, error) {
	cleanedSrcKey, err := c.cleanKey(srcKey)
	if err != nil {
		return nil, &omnistore.Error{Op: "Copy", Bucket: srcBucket, Key: srcKey, Err: err}
	}
	cleanedDstKey, err := c.cleanKey(dstKey)
	if err != nil {
		return nil, &omnistore.Error{Op: "Copy", Bucket: dstBucket, Key: dstKey, Err: err}
	}

	// Get source item ID.
	srcStat, err := c.Stat(ctx, srcBucket, cleanedSrcKey)
	if err != nil {
		return nil, err // Stat already wraps the error.
	}
	srcIDVal := srcStat.Custom["onedrive_id"]
	srcID, ok := srcIDVal.(string)
	if !ok || srcID == "" {
		return nil, &omnistore.Error{Op: "Copy", Bucket: srcBucket, Key: cleanedSrcKey, Err: fmt.Errorf("source item ID not found")}
	}

	// Determine destination parent folder.
	dstParentPath := c.getItemPath(dstBucket, "")
	resp, err := c.makeRequest(ctx, "GET", dstParentPath, nil, nil)
	if err != nil {
		return nil, &omnistore.Error{Op: "Copy", Bucket: dstBucket, Key: cleanedDstKey, Err: fmt.Errorf("failed to get destination folder info: %w", err)}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &omnistore.Error{Op: "Copy", Bucket: dstBucket, Key: cleanedDstKey, Err: fmt.Errorf("destination folder not found")}
	}

	var dstParentItem DriveItem
	if err := json.NewDecoder(resp.Body).Decode(&dstParentItem); err != nil {
		return nil, &omnistore.Error{Op: "Copy", Bucket: dstBucket, Key: cleanedDstKey, Err: fmt.Errorf("failed to decode destination folder info: %w", err)}
	}

	// Prepare copy request body.
	copyPayload := map[string]interface{}{
		"parentReference": map[string]string{
			"driveId": c.config.DriveID,
			"id":      dstParentItem.ID,
		},
		"name": cleanedDstKey,
	}
	payloadBytes, err := json.Marshal(copyPayload)
	if err != nil {
		return nil, &omnistore.Error{Op: "Copy", Bucket: dstBucket, Key: cleanedDstKey, Err: fmt.Errorf("failed to marshal copy payload: %w", err)}
	}

	// The copy operation is asynchronous. The response contains a URL to monitor progress.
	// For simplicity, we'll treat it as synchronous and just return what we can.
	endpoint := fmt.Sprintf("%s/items/%s/copy", c.drivePrefix, srcID)
	copyResp, err := c.makeRequest(ctx, "POST", endpoint, bytes.NewReader(payloadBytes), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return nil, &omnistore.Error{Op: "Copy", Bucket: dstBucket, Key: cleanedDstKey, Err: err}
	}
	defer copyResp.Body.Close()

	if copyResp.StatusCode != http.StatusAccepted {
		bodyBytes, _ := io.ReadAll(copyResp.Body)
		return nil, &omnistore.Error{Op: "Copy", Bucket: dstBucket, Key: cleanedDstKey, Err: fmt.Errorf("API error %d: %s", copyResp.StatusCode, string(bodyBytes))}
	}

	// Since the copy is async, we can't get the final metadata immediately.
	// We'll return a placeholder meta based on the source.
	// A more robust implementation would poll the monitor URL.
	return &omnistore.ObjectMeta{
		Size:         srcStat.Size,
		LastModified: time.Now(), // Approximation
		Custom: map[string]interface{}{
			"key": cleanedDstKey,
		},
	}, nil
}

// driveItemToObjectMeta converts a DriveItem to ObjectMeta.
func (c *Client) driveItemToObjectMeta(item *DriveItem, key string) *omnistore.ObjectMeta {
	meta := &omnistore.ObjectMeta{
		Size:         item.Size,
		LastModified: item.LastModifiedDateTime,
		ETag:         item.ETag,
		Custom: map[string]interface{}{
			"key":         key,
			"onedrive_id": item.ID,
		},
	}

	if item.File != nil {
		meta.ContentType = item.File.MimeType
	}
	if item.DownloadURL != "" {
		meta.Custom["downloadURL"] = item.DownloadURL
	}

	return meta
}

// Unsupported operations

func (c *Client) MultipartUpload(ctx context.Context, bucket, key string, opts *omnistore.PutOptions) (string, error) {
	// OneDrive supports resumable uploads, but this is a more complex flow.
	return "", &omnistore.Error{Op: "MultipartUpload", Bucket: bucket, Key: key, Err: ErrUnsupported}
}

func (c *Client) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	return "", &omnistore.Error{Op: "MultipartUploadPart", Bucket: bucket, Key: key, Err: ErrUnsupported}
}

// Caps returns the capabilities of the OneDrive driver.
func (c *Client) Caps() omnistore.Capabilities {
	return omnistore.Capabilities{
		Presign:        false, // Not supported.
		Multipart:      false, // Resumable uploads exist but are not the same as S3 multipart.
		ServerSideCopy: true,  // Supported via item/copy.
		Metadata:       false, // No arbitrary key-value metadata.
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

package omnistore

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Middleware represents a function that wraps a Client with additional behavior.
// It takes a Client and returns a new Client with the middleware's functionality applied.
type Middleware func(Client) Client

// Provider defines the interface for metrics collection.
// Implementations can emit counters, timers, and other metrics.
type Provider interface {
	// Counter increments a counter metric by the given value.
	// The name should be a dot-separated metric name (e.g., "omnistore.put.count").
	Counter(name string, value int64, tags map[string]string)

	// Timer records a timing metric with the given duration.
	// The name should be a dot-separated metric name (e.g., "omnistore.put.duration").
	Timer(name string, duration time.Duration, tags map[string]string)

	// Gauge sets a gauge metric to the given value.
	// The name should be a dot-separated metric name (e.g., "omnistore.size.bytes").
	Gauge(name string, value float64, tags map[string]string)
}

// WithLogging returns a middleware that logs all operations performed on the client.
// It logs the operation name, bucket, key, size (when applicable), latency, and any errors.
func WithLogging(logger Logger) Middleware {
	return func(client Client) Client {
		return &loggingClient{
			client: client,
			logger: logger,
		}
	}
}

// WithMetrics returns a middleware that emits metrics for all operations performed on the client.
// It emits counters for operations and timers for latency measurement.
func WithMetrics(provider Provider) Middleware {
	return func(client Client) Client {
		return &metricsClient{
			client:   client,
			provider: provider,
		}
	}
}

// loggingClient wraps a Client and logs all operations.
type loggingClient struct {
	client Client
	logger Logger
}

func (l *loggingClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := l.client.Put(ctx, bucket, key, data, opts)

	size := int64(-1)
	if meta != nil {
		size = meta.Size
	}

	l.logOperation("Put", bucket, key, size, time.Since(start), err)
	return meta, err
}

func (l *loggingClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	start := time.Now()
	rc, meta, err := l.client.Get(ctx, bucket, key)

	size := int64(-1)
	if meta != nil {
		size = meta.Size
	}

	l.logOperation("Get", bucket, key, size, time.Since(start), err)
	return rc, meta, err
}

func (l *loggingClient) Delete(ctx context.Context, bucket, key string) error {
	start := time.Now()
	err := l.client.Delete(ctx, bucket, key)
	l.logOperation("Delete", bucket, key, -1, time.Since(start), err)
	return err
}

func (l *loggingClient) Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := l.client.Stat(ctx, bucket, key)

	size := int64(-1)
	if meta != nil {
		size = meta.Size
	}

	l.logOperation("Stat", bucket, key, size, time.Since(start), err)
	return meta, err
}

func (l *loggingClient) List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error) {
	start := time.Now()
	page, err := l.client.List(ctx, bucket, opts)

	count := int64(0)
	if page != nil {
		count = int64(len(page.Objects))
	}
	l.logOperation("List", bucket, "", count, time.Since(start), err)
	return page, err
}

func (l *loggingClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := l.client.Copy(ctx, srcBucket, srcKey, dstBucket, dstKey)

	size := int64(-1)
	if meta != nil {
		size = meta.Size
	}

	l.logOperation("Copy", fmt.Sprintf("%s/%s->%s/%s", srcBucket, srcKey, dstBucket, dstKey), "", size, time.Since(start), err)
	return meta, err
}

func (l *loggingClient) MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error) {
	start := time.Now()
	uploadID, err := l.client.MultipartUpload(ctx, bucket, key, opts)
	l.logOperation("MultipartUpload", bucket, key, -1, time.Since(start), err)
	return uploadID, err
}

func (l *loggingClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	start := time.Now()
	etag, err := l.client.MultipartUploadPart(ctx, bucket, key, uploadID, partNumber, data)
	l.logOperation("MultipartUploadPart", bucket, fmt.Sprintf("%s#%d", key, partNumber), -1, time.Since(start), err)
	return etag, err
}

func (l *loggingClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := l.client.MultipartComplete(ctx, bucket, key, uploadID, parts)

	size := int64(-1)
	if meta != nil {
		size = meta.Size
	}

	l.logOperation("MultipartComplete", bucket, key, size, time.Since(start), err)
	return meta, err
}

func (l *loggingClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	start := time.Now()
	err := l.client.MultipartAbort(ctx, bucket, key, uploadID)
	l.logOperation("MultipartAbort", bucket, key, -1, time.Since(start), err)
	return err
}

func (l *loggingClient) PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	start := time.Now()
	presignedURL, err := l.client.PresignGet(ctx, bucket, key, opts)
	l.logOperation("PresignGet", bucket, key, -1, time.Since(start), err)
	return presignedURL, err
}

func (l *loggingClient) PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	start := time.Now()
	presignedURL, err := l.client.PresignPut(ctx, bucket, key, opts)
	l.logOperation("PresignPut", bucket, key, -1, time.Since(start), err)
	return presignedURL, err
}

func (l *loggingClient) Caps() Capabilities {
	return l.client.Caps()
}

func (l *loggingClient) logOperation(op, bucket, key string, size int64, latency time.Duration, err error) {
	if err != nil {
		l.logger.Errorf("omnistore.%s bucket=%s key=%s size=%d latency=%v error=%v",
			op, bucket, key, size, latency, err)
	} else {
		l.logger.Infof("omnistore.%s bucket=%s key=%s size=%d latency=%v",
			op, bucket, key, size, latency)
	}
}

// metricsClient wraps a Client and emits metrics for all operations.
type metricsClient struct {
	client   Client
	provider Provider
}

func (m *metricsClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := m.client.Put(ctx, bucket, key, data, opts)

	tags := map[string]string{"operation": "put", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	if meta != nil {
		m.provider.Gauge("omnistore.object.size", float64(meta.Size), tags)
	}

	return meta, err
}

func (m *metricsClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	start := time.Now()
	rc, meta, err := m.client.Get(ctx, bucket, key)

	tags := map[string]string{"operation": "get", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	if meta != nil {
		m.provider.Gauge("omnistore.object.size", float64(meta.Size), tags)
	}

	return rc, meta, err
}

func (m *metricsClient) Delete(ctx context.Context, bucket, key string) error {
	start := time.Now()
	err := m.client.Delete(ctx, bucket, key)

	tags := map[string]string{"operation": "delete", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	return err
}

func (m *metricsClient) Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := m.client.Stat(ctx, bucket, key)

	tags := map[string]string{"operation": "stat", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	if meta != nil {
		m.provider.Gauge("omnistore.object.size", float64(meta.Size), tags)
	}

	return meta, err
}

func (m *metricsClient) List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error) {
	start := time.Now()
	page, err := m.client.List(ctx, bucket, opts)

	tags := map[string]string{"operation": "list", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	count := float64(0)
	if page != nil {
		count = float64(len(page.Objects))
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)
	m.provider.Gauge("omnistore.list.count", count, tags)

	return page, err
}

func (m *metricsClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := m.client.Copy(ctx, srcBucket, srcKey, dstBucket, dstKey)

	tags := map[string]string{"operation": "copy", "src_bucket": srcBucket, "dst_bucket": dstBucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	if meta != nil {
		m.provider.Gauge("omnistore.object.size", float64(meta.Size), tags)
	}

	return meta, err
}

func (m *metricsClient) MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error) {
	start := time.Now()
	uploadID, err := m.client.MultipartUpload(ctx, bucket, key, opts)

	tags := map[string]string{"operation": "multipart_upload", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	return uploadID, err
}

func (m *metricsClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	start := time.Now()
	etag, err := m.client.MultipartUploadPart(ctx, bucket, key, uploadID, partNumber, data)

	tags := map[string]string{"operation": "multipart_upload_part", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	return etag, err
}

func (m *metricsClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error) {
	start := time.Now()
	meta, err := m.client.MultipartComplete(ctx, bucket, key, uploadID, parts)

	tags := map[string]string{"operation": "multipart_complete", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	if meta != nil {
		m.provider.Gauge("omnistore.object.size", float64(meta.Size), tags)
	}

	return meta, err
}

func (m *metricsClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	start := time.Now()
	err := m.client.MultipartAbort(ctx, bucket, key, uploadID)

	tags := map[string]string{"operation": "multipart_abort", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	return err
}

func (m *metricsClient) PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	start := time.Now()
	presignedURL, err := m.client.PresignGet(ctx, bucket, key, opts)

	tags := map[string]string{"operation": "presign_get", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	return presignedURL, err
}

func (m *metricsClient) PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	start := time.Now()
	presignedURL, err := m.client.PresignPut(ctx, bucket, key, opts)

	tags := map[string]string{"operation": "presign_put", "bucket": bucket}
	if err != nil {
		tags["error"] = "true"
	}

	m.provider.Counter("omnistore.operation.count", 1, tags)
	m.provider.Timer("omnistore.operation.duration", time.Since(start), tags)

	return presignedURL, err
}

func (m *metricsClient) Caps() Capabilities {
	return m.client.Caps()
}

// WithRateLimit returns a middleware that applies rate limiting to all operations.
// It uses a token bucket algorithm with the specified requests per second (rps) and burst capacity.
func WithRateLimit(rps float64, burst int) Middleware {
	return func(client Client) Client {
		return &rateLimitClient{
			client:  client,
			limiter: rate.NewLimiter(rate.Limit(rps), burst),
		}
	}
}

// rateLimitClient wraps a Client and applies rate limiting to all operations.
type rateLimitClient struct {
	client  Client
	limiter *rate.Limiter
}

func (r *rateLimitClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	return r.client.Put(ctx, bucket, key, data, opts)
}

func (r *rateLimitClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, nil, err
	}
	return r.client.Get(ctx, bucket, key)
}

func (r *rateLimitClient) Delete(ctx context.Context, bucket, key string) error {
	if err := r.limiter.Wait(ctx); err != nil {
		return err
	}
	return r.client.Delete(ctx, bucket, key)
}

func (r *rateLimitClient) Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	return r.client.Stat(ctx, bucket, key)
}

func (r *rateLimitClient) List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	return r.client.List(ctx, bucket, opts)
}

func (r *rateLimitClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	return r.client.Copy(ctx, srcBucket, srcKey, dstBucket, dstKey)
}

func (r *rateLimitClient) MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return "", err
	}
	return r.client.MultipartUpload(ctx, bucket, key, opts)
}

func (r *rateLimitClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return "", err
	}
	return r.client.MultipartUploadPart(ctx, bucket, key, uploadID, partNumber, data)
}

func (r *rateLimitClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	return r.client.MultipartComplete(ctx, bucket, key, uploadID, parts)
}

func (r *rateLimitClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	if err := r.limiter.Wait(ctx); err != nil {
		return err
	}
	return r.client.MultipartAbort(ctx, bucket, key, uploadID)
}

func (r *rateLimitClient) PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	return r.client.PresignGet(ctx, bucket, key, opts)
}

func (r *rateLimitClient) PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	if err := r.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	return r.client.PresignPut(ctx, bucket, key, opts)
}

func (r *rateLimitClient) Caps() Capabilities {
	return r.client.Caps()
}

// WithReadCache returns a middleware that adds an in-memory LRU cache for Get and Stat operations.
// maxEntries limits the number of cached items, maxBytes limits the total cache size.
// Cached items have a default TTL of 5 minutes.
func WithReadCache(maxEntries, maxBytes int) Middleware {
	return func(client Client) Client {
		return &cacheClient{
			client: client,
			cache:  newLRUCache(maxEntries, maxBytes),
		}
	}
}

// cacheClient wraps a Client and adds caching for read operations.
type cacheClient struct {
	client Client
	cache  *lruCache
}

func (c *cacheClient) Put(ctx context.Context, bucket, key string, data io.Reader, opts *PutOptions) (*ObjectMeta, error) {
	// Invalidate cache entry on Put
	c.cache.delete(bucket + "/" + key)
	return c.client.Put(ctx, bucket, key, data, opts)
}

func (c *cacheClient) Get(ctx context.Context, bucket, key string) (io.ReadCloser, *ObjectMeta, error) {
	cacheKey := bucket + "/" + key

	// Check cache first
	if entry := c.cache.get(cacheKey); entry != nil && !entry.isExpired() {
		if entry.data != nil {
			// Return cached data as ReadCloser
			return io.NopCloser(strings.NewReader(string(entry.data))), entry.meta, nil
		}
	}

	// Cache miss - fetch from underlying client
	rc, meta, err := c.client.Get(ctx, bucket, key)
	if err != nil {
		return nil, nil, err
	}

	// Read the data to cache it
	data, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		return nil, meta, err
	}

	// Cache the data and metadata
	c.cache.put(cacheKey, data, meta)

	// Return fresh ReadCloser
	return io.NopCloser(strings.NewReader(string(data))), meta, nil
}

func (c *cacheClient) Delete(ctx context.Context, bucket, key string) error {
	// Invalidate cache entry on Delete
	c.cache.delete(bucket + "/" + key)
	return c.client.Delete(ctx, bucket, key)
}

func (c *cacheClient) Stat(ctx context.Context, bucket, key string) (*ObjectMeta, error) {
	cacheKey := bucket + "/" + key

	// Check cache first
	if entry := c.cache.get(cacheKey); entry != nil && !entry.isExpired() {
		return entry.meta, nil
	}

	// Cache miss - fetch from underlying client
	meta, err := c.client.Stat(ctx, bucket, key)
	if err != nil {
		return nil, err
	}

	// Cache metadata only (no data for Stat)
	c.cache.put(cacheKey, nil, meta)

	return meta, nil
}

func (c *cacheClient) List(ctx context.Context, bucket string, opts *ListOptions) (*ListPage, error) {
	// List operations are not cached as they can be large and change frequently
	return c.client.List(ctx, bucket, opts)
}

func (c *cacheClient) Copy(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) (*ObjectMeta, error) {
	// Invalidate destination cache entry
	c.cache.delete(dstBucket + "/" + dstKey)
	return c.client.Copy(ctx, srcBucket, srcKey, dstBucket, dstKey)
}

func (c *cacheClient) MultipartUpload(ctx context.Context, bucket, key string, opts *PutOptions) (string, error) {
	return c.client.MultipartUpload(ctx, bucket, key, opts)
}

func (c *cacheClient) MultipartUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int, data io.Reader) (string, error) {
	return c.client.MultipartUploadPart(ctx, bucket, key, uploadID, partNumber, data)
}

func (c *cacheClient) MultipartComplete(ctx context.Context, bucket, key, uploadID string, parts []string) (*ObjectMeta, error) {
	// Invalidate cache entry on completion
	c.cache.delete(bucket + "/" + key)
	return c.client.MultipartComplete(ctx, bucket, key, uploadID, parts)
}

func (c *cacheClient) MultipartAbort(ctx context.Context, bucket, key, uploadID string) error {
	return c.client.MultipartAbort(ctx, bucket, key, uploadID)
}

func (c *cacheClient) PresignGet(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	return c.client.PresignGet(ctx, bucket, key, opts)
}

func (c *cacheClient) PresignPut(ctx context.Context, bucket, key string, opts *PresignOptions) (*url.URL, error) {
	return c.client.PresignPut(ctx, bucket, key, opts)
}

func (c *cacheClient) Caps() Capabilities {
	return c.client.Caps()
}

// Simple LRU cache implementation

type cacheEntry struct {
	key        string
	data       []byte
	meta       *ObjectMeta
	expiry     time.Time
	prev, next *cacheEntry
}

func (e *cacheEntry) isExpired() bool {
	return time.Now().After(e.expiry)
}

type lruCache struct {
	mu           sync.RWMutex
	maxEntries   int
	maxBytes     int
	entries      map[string]*cacheEntry
	head, tail   *cacheEntry
	currentBytes int
	ttl          time.Duration
}

func newLRUCache(maxEntries, maxBytes int) *lruCache {
	c := &lruCache{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		entries:    make(map[string]*cacheEntry),
		ttl:        5 * time.Minute, // Default TTL
	}
	// Initialize doubly-linked list with sentinel nodes
	c.head = &cacheEntry{}
	c.tail = &cacheEntry{}
	c.head.next = c.tail
	c.tail.prev = c.head
	return c
}

func (c *lruCache) get(key string) *cacheEntry {
	c.mu.RLock()
	entry, exists := c.entries[key]
	c.mu.RUnlock()

	if !exists || entry.isExpired() {
		if exists {
			c.delete(key) // Clean up expired entry
		}
		return nil
	}

	// Move to front (most recently used)
	c.mu.Lock()
	c.moveToFront(entry)
	c.mu.Unlock()

	return entry
}

func (c *lruCache) put(key string, data []byte, meta *ObjectMeta) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Check if entry already exists
	if existing, exists := c.entries[key]; exists {
		// Update existing entry
		c.currentBytes -= len(existing.data)
		existing.data = data
		existing.meta = meta
		existing.expiry = time.Now().Add(c.ttl)
		c.currentBytes += len(data)
		c.moveToFront(existing)
		return
	}

	// Create new entry
	entry := &cacheEntry{
		key:    key,
		data:   data,
		meta:   meta,
		expiry: time.Now().Add(c.ttl),
	}

	c.entries[key] = entry
	c.currentBytes += len(data)
	c.addToFront(entry)

	// Evict if necessary
	c.evictIfNeeded()
}

func (c *lruCache) delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, exists := c.entries[key]; exists {
		delete(c.entries, key)
		c.currentBytes -= len(entry.data)
		c.removeFromList(entry)
	}
}

func (c *lruCache) evictIfNeeded() {
	// Evict least recently used entries if we exceed limits
	for (c.maxEntries > 0 && len(c.entries) > c.maxEntries) ||
		(c.maxBytes > 0 && c.currentBytes > c.maxBytes) {

		if c.tail.prev == c.head {
			break // No entries to evict
		}

		// Remove least recently used (tail.prev)
		lru := c.tail.prev
		delete(c.entries, lru.key)
		c.currentBytes -= len(lru.data)
		c.removeFromList(lru)
	}
}

func (c *lruCache) moveToFront(entry *cacheEntry) {
	c.removeFromList(entry)
	c.addToFront(entry)
}

func (c *lruCache) addToFront(entry *cacheEntry) {
	entry.prev = c.head
	entry.next = c.head.next
	c.head.next.prev = entry
	c.head.next = entry
}

func (c *lruCache) removeFromList(entry *cacheEntry) {
	entry.prev.next = entry.next
	entry.next.prev = entry.prev
}

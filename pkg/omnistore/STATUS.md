# API Status and Stability

This document describes the maturity level of different parts of the omnistore library API and planned changes before v1.0.0.

## Stability Levels

- **Alpha**: Experimental, may change significantly
- **Beta**: API mostly stable, minor changes possible
- **Stable**: Backwards compatible, follows semantic versioning

## Core Interfaces

### Client Interface

| Method | Status | Notes |
|--------|--------|-------|
| `Put` | **Beta** | Signature stable, may add optional parameters |
| `Get` | **Beta** | Signature stable |
| `Delete` | **Stable** | Will not change |
| `Stat` | **Stable** | Will not change |
| `List` | **Beta** | May add more ListOptions fields |
| `Copy` | **Beta** | May add CopyOptions parameter |
| `MultipartUpload` | **Beta** | May enhance options |
| `MultipartUploadPart` | **Beta** | Stable signature |
| `MultipartComplete` | **Beta** | May change part format |
| `MultipartAbort` | **Stable** | Will not change |
| `PresignGet` | **Beta** | May add more options |
| `PresignPut` | **Beta** | May add more options |
| `Caps` | **Stable** | Interface stable, new capabilities may be added |

### Driver Interface

| Method | Status | Notes |
|--------|--------|-------|
| `Name` | **Stable** | Will not change |
| `Open` | **Beta** | May add validation parameters |

## Core Types

### ObjectMeta

| Field | Status | Notes |
|-------|--------|-------|
| `Key` | **Stable** | Will not change |
| `Size` | **Stable** | Will not change |
| `ETag` | **Stable** | Will not change |
| `ContentType` | **Stable** | Will not change |
| `Checksum` | **Beta** | May add checksum type field |
| `LastModified` | **Stable** | Will not change |
| `Custom` | **Beta** | Type may change to more specific interface |

### PutOptions

| Field | Status | Notes |
|-------|--------|-------|
| `ContentType` | **Stable** | Will not change |
| `Metadata` | **Stable** | Will not change |
| `Checksum` | **Beta** | May add checksum type specification |
| `IfNoneMatch` | **Beta** | May add more conditional options |
| `Progress` | **Beta** | May add more callback types |

### ListOptions

| Field | Status | Notes |
|-------|--------|-------|
| `Prefix` | **Stable** | Will not change |
| `Delimiter` | **Stable** | Will not change |
| `Recursive` | **Stable** | Will not change |
| `PageSize` | **Stable** | Will not change |
| `Cursor` | **Stable** | Will not change |

**Planned additions**:
- `SortBy` field for result ordering
- `Filters` for advanced filtering

### PresignOptions

| Field | Status | Notes |
|-------|--------|-------|
| `Method` | **Stable** | Will not change |
| `Expiry` | **Stable** | Will not change |
| `ContentType` | **Beta** | May add validation |
| `Headers` | **Beta** | May add header validation |

**Planned additions**:
- `MaxSize` for upload size limits
- `AllowedContentTypes` for content type restrictions

### Capabilities

| Field | Status | Notes |
|-------|--------|-------|
| `Presign` | **Stable** | Will not change |
| `Multipart` | **Stable** | Will not change |
| `ServerSideCopy` | **Stable** | Will not change |
| `Metadata` | **Stable** | Will not change |

**Planned additions**:
- `Encryption` for server-side encryption support
- `Versioning` for object versioning support
- `Atomic` for atomic operation support

### ListPage

| Field | Status | Notes |
|-------|--------|-------|
| `Objects` | **Stable** | Will not change |
| `NextCursor` | **Stable** | Will not change |
| `CommonPrefixes` | **Beta** | May add more prefix information |

## Registry Functions

| Function | Status | Notes |
|----------|--------|-------|
| `Register` | **Stable** | Will not change |
| `Open` | **Beta** | May add validation options |
| `OpenFromDSN` | **Beta** | May add parsing options |

## Helper Functions

| Function | Status | Notes |
|----------|--------|-------|
| `PutBytes` | **Stable** | Will not change |
| `GetBytes` | **Stable** | Will not change |
| `PutFile` | **Stable** | Will not change |
| `GetFile` | **Stable** | Will not change |
| `CleanKey` | **Stable** | Will not change (security-critical) |
| `ValidateKey` | **Stable** | Will not change (security-critical) |
| `MustCleanKey` | **Stable** | Will not change |
| `ParseDSN` | **Beta** | May add more DSN formats |

## Middleware

### WithLogging

| Aspect | Status | Notes |
|--------|--------|-------|
| Function signature | **Stable** | Will not change |
| Logger interface | **Beta** | May add structured logging methods |

### WithRateLimit

| Aspect | Status | Notes |
|--------|--------|-------|
| Function signature | **Stable** | Will not change |
| Rate limiting algorithm | **Beta** | May improve algorithm |

### WithReadCache

| Aspect | Status | Notes |
|--------|--------|-------|
| Function signature | **Beta** | May add TTL parameter |
| Cache implementation | **Alpha** | May change to more sophisticated cache |

**Planned middleware**:
- `WithMetrics` - Metrics collection
- `WithRetry` - Automatic retry logic
- `WithCircuitBreaker` - Circuit breaker pattern

## Error Handling

### Error Types

| Type/Constant | Status | Notes |
|---------------|--------|-------|
| `Error` struct | **Stable** | Will not change |
| `ErrNotFound` | **Stable** | Will not change |
| `ErrAlreadyExists` | **Stable** | Will not change |
| `ErrUnauthorized` | **Stable** | Will not change |
| `ErrForbidden` | **Stable** | Will not change |
| `ErrPreconditionFailed` | **Beta** | May add more specific error types |
| `ErrQuotaExceeded` | **Stable** | Will not change |
| `ErrCanceled` | **Stable** | Will not change |
| `ErrTransient` | **Stable** | Will not change |

### Error Functions

| Function | Status | Notes |
|----------|--------|-------|
| `Is` | **Stable** | Will not change |

## Drivers

### Filesystem Driver

| Aspect | Status | Notes |
|--------|--------|-------|
| Basic operations | **Stable** | Will not change |
| Path handling | **Stable** | Security-critical, will not change |
| Atomic operations | **Stable** | Will not change |

### S3 Driver

| Aspect | Status | Notes |
|--------|--------|-------|
| Basic operations | **Beta** | May add more S3 features |
| Presigning | **Beta** | May add more presign options |
| Multipart | **Beta** | May optimize part size handling |
| Error mapping | **Beta** | May improve AWS error translation |

### Cloud Provider Drivers (Google Drive, OneDrive, Dropbox)

| Aspect | Status | Notes |
|--------|--------|-------|
| Basic operations | **Beta** | May add more provider-specific features |
| Token handling | **Alpha** | May add token refresh logic |
| Error handling | **Beta** | May improve error translation |

## Planned Changes Before v1.0.0

### Breaking Changes

1. **Custom field type change**: `ObjectMeta.Custom` may change from `map[string]interface{}` to a more type-safe interface
2. **Cache middleware signature**: `WithReadCache` may add TTL parameter
3. **Driver configuration**: May standardize configuration format across drivers

### New Features

1. **Server-side encryption**: Add SSE support for S3 driver
2. **Object versioning**: Add versioning support where available
3. **Batch operations**: Add batch put/delete operations
4. **Streaming list**: Add streaming list operations for large result sets
5. **Advanced filtering**: Add server-side filtering capabilities
6. **Metrics middleware**: Built-in metrics collection
7. **Retry middleware**: Configurable retry logic
8. **Circuit breaker**: Failure protection middleware

### Performance Improvements

1. **Connection pooling**: Improve connection reuse
2. **Concurrent uploads**: Parallel multipart uploads
3. **Smart caching**: More sophisticated cache eviction
4. **Compression**: Optional compression for small files

### Security Enhancements

1. **Token validation**: Enhanced token format validation
2. **Access logging**: Detailed access logging options
3. **Rate limiting**: More sophisticated rate limiting algorithms
4. **Audit trail**: Operation audit trail support

## Migration Strategy

### From Beta to Stable

When promoting APIs from Beta to Stable:

1. **Final API review**: Comprehensive review of method signatures
2. **Documentation update**: Complete API documentation
3. **Test coverage**: Ensure >95% test coverage
4. **Performance validation**: Benchmark all operations
5. **Security audit**: Security review of all code paths

### Breaking Change Process

For breaking changes before v1.0.0:

1. **Deprecation warning**: Add deprecation notices in prior minor version
2. **Migration guide**: Provide detailed migration instructions
3. **Compatibility shims**: Temporary compatibility layer when possible
4. **Community notice**: Announce breaking changes in advance

### Version 1.0.0 Criteria

The library will reach v1.0.0 when:

- [ ] All core interfaces are **Stable**
- [ ] All basic driver operations are **Stable**
- [ ] Test coverage >90%
- [ ] Performance benchmarks established
- [ ] Security audit completed
- [ ] Documentation complete
- [ ] Production deployments validated
- [ ] Community feedback incorporated

## Backwards Compatibility

### Current Promise (v0.x)

- Patch versions (0.1.1, 0.1.2): No breaking changes
- Minor versions (0.2.0, 0.3.0): May include breaking changes with migration guide
- All breaking changes documented in CHANGELOG.md

### Future Promise (v1.x+)

- Patch versions: Bug fixes only, no API changes
- Minor versions: New features, backwards compatible
- Major versions: Breaking changes with 12-month deprecation period

## Feedback and Contributions

We welcome feedback on API design and stability concerns:

- **GitHub Issues**: Report API concerns or suggestions
- **Discussions**: General API design discussions
- **Pull Requests**: Proposed improvements with rationale

Please review this status document when:
- Planning production deployments
- Reporting compatibility issues
- Contributing new features
- Updating dependencies

This document is updated with each release to reflect current API status.
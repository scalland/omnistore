# Omnistore Driver Capability Matrix

Generated on: 2025-09-14 07:26:31 UTC

This table shows the capabilities supported by each omnistore driver.

| Driver | Put | Get | Stat | Delete | List | PresignGet | PresignPut | MultipartUpload | ServerSideEncryption | ProgressCallbacks | Checksums | ConditionalWrites | Metadata | Notes |
|--------|--------|--------|--------|--------|--------|--------|--------|--------|--------|--------|--------|--------|--------|-------|
| **dropbox** | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | Dropbox API; requires App token (config error: omnistore: Open: failed to open driver "dropbox": omnistore: Open: dropbox driver requires 'access_token' configuration) |
| **file** | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | Unknown driver configuration (config error: omnistore: Open: failed to open driver "file": omnistore: Open: filesystem driver expects *Config or map[string]string, got <nil>) |
| **gdrive** | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | Google Drive API; requires OAuth token (config error: omnistore: Open: failed to open driver "gdrive": omnistore: Open: gdrive driver requires 'folder_id' configuration) |
| **onedrive** | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | Microsoft OneDrive API; requires OAuth token (config error: omnistore: Open: failed to open driver "onedrive": omnistore: Open: onedrive driver requires 'access_token' configuration) |
| **s3** | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ | ✅ | ✅ | ✅ | AWS S3 and S3-compatible storage (MinIO, etc.) |

## Legend

- ✅ = Supported
- ❌ = Not supported or not applicable

## Capability Descriptions

- **Put**: Upload objects to storage
- **Get**: Download objects from storage
- **Stat**: Get object metadata
- **Delete**: Delete objects from storage
- **List**: List objects with pagination
- **PresignGet**: Generate pre-signed GET URLs
- **PresignPut**: Generate pre-signed PUT URLs
- **MultipartUpload**: Support for multipart uploads
- **ServerSideEncryption**: Built-in server-side encryption
- **ProgressCallbacks**: Progress tracking during uploads
- **Checksums**: Checksum validation
- **ConditionalWrites**: Conditional operations (if-none-match, etc)
- **Metadata**: Custom object metadata support

## Notes

- All drivers support basic CRUD operations (Put, Get, Stat, Delete, List)
- Progress callbacks and metadata support are implemented at the omnistore level
- Presigned URL support varies by cloud provider capabilities
- Server-side encryption availability depends on the storage backend
- Some features may require specific configuration or credentials to function

## Driver Usage Examples

### File System
```go
client, err := omnistore.Open(ctx, "filesystem", map[string]string{
    "root": "/path/to/storage",
})
```

### Amazon S3
```go
client, err := omnistore.Open(ctx, "s3", map[string]string{
    "region": "us-east-1",
    "bucket": "my-bucket",
    "access_key": "AKIAIOSFODNN7EXAMPLE",
    "secret_key": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
})
```

### Google Drive
```go
client, err := omnistore.Open(ctx, "gdrive", map[string]string{
    "token": "ya29.your-oauth-token",
})
```

### Microsoft OneDrive
```go
client, err := omnistore.Open(ctx, "onedrive", map[string]string{
    "token": "your-oauth-token",
})
```

### Dropbox
```go
client, err := omnistore.Open(ctx, "dropbox", map[string]string{
    "token": "your-access-token",
})
```

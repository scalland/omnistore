# Omnistore

[![Go Reference](https://pkg.go.dev/badge/github.com/scalland/omnistore.svg)](https://pkg.go.dev/github.com/scalland/omnistore)
[![CI](https://github.com/scalland/omnistore/workflows/CI/badge.svg)](https://github.com/scalland/omnistore/actions)
[![Coverage](https://codecov.io/gh/scalland/omnistore/branch/main/graph/badge.svg)](https://codecov.io/gh/scalland/omnistore)

Omnistore is a unified Go library for object storage operations across multiple cloud providers and storage backends. It provides a consistent interface for working with files, whether they're stored locally, in Amazon S3, Google Drive, OneDrive, Dropbox, or other storage systems.

## Features

- **Unified Interface**: Single API for all storage backends
- **Multiple Backends**: Filesystem, AWS S3, Google Drive, OneDrive, Dropbox
- **Capability Detection**: Runtime feature discovery (presigning, multipart, etc.)
- **Security First**: Path traversal protection, input validation
- **Middleware Support**: Logging, metrics, caching, rate limiting
- **DSN-based Configuration**: Database-style connection strings
- **Context Awareness**: Full context.Context support for cancellation
- **Progress Tracking**: Upload/download progress callbacks
- **Type Safety**: Comprehensive error handling with typed errors

## Supported Backends

| Backend | Scheme | Put/Get/Delete | List | Copy | Presign | Multipart | Metadata |
|---------|--------|----------------|------|------|---------|-----------|----------|
| Filesystem | `file://` | ✅ | ✅ | ✅ | ❌ | Simple | ✅ |
| AWS S3 | `s3://` | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| Google Drive | `gdrive://` | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |
| OneDrive | `onedrive://` | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |
| Dropbox | `dropbox://` | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |

## Quick Start

### Installation

```bash
go get github.com/scalland/omnistore
```

### Basic Usage

```go
package main

import (
    "context"
    "fmt"
    "strings"

    "github.com/scalland/omnistore/pkg/omnistore"
    _ "github.com/scalland/omnistore/drivers/filesystem" // Import filesystem driver
)

func main() {
    ctx := context.Background()

    // Open a filesystem-based client
    client, err := omnistore.OpenFromDSN(ctx, "file:///tmp/storage")
    if err != nil {
        panic(err)
    }

    // Upload a file
    content := strings.NewReader("Hello, Omnistore!")
    meta, err := client.Put(ctx, "my-bucket", "hello.txt", content, nil)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Uploaded %d bytes\\n", meta.Size)

    // Download the file
    reader, meta, err := client.Get(ctx, "my-bucket", "hello.txt")
    if err != nil {
        panic(err)
    }
    defer reader.Close()

    // Read the content
    data := make([]byte, meta.Size)
    reader.Read(data)
    fmt.Printf("Downloaded: %s\\n", string(data))

    // List objects
    page, err := client.List(ctx, "my-bucket", &omnistore.ListOptions{})
    if err != nil {
        panic(err)
    }

    for _, obj := range page.Objects {
        fmt.Printf("Object: %s (%d bytes)\\n", obj.Key, obj.Size)
    }

    // Delete the file
    err = client.Delete(ctx, "my-bucket", "hello.txt")
    if err != nil {
        panic(err)
    }
    fmt.Println("File deleted")
}
```

### AWS S3 Usage

```go
package main

import (
    "context"
    "strings"

    "github.com/scalland/omnistore/pkg/omnistore"
    _ "github.com/scalland/omnistore/drivers/s3" // Import S3 driver
)

func main() {
    ctx := context.Background()

    // Open S3 client with credentials
    dsn := "s3://AKIAIOSFODNN7EXAMPLE:wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY@us-west-2"
    client, err := omnistore.OpenFromDSN(ctx, dsn)
    if err != nil {
        panic(err)
    }

    // Check capabilities
    caps := client.Caps()
    if caps.Presign {
        // Generate pre-signed URL for upload
        opts := &omnistore.PresignOptions{
            Method: "PUT",
            Expiry: 15 * time.Minute,
        }
        url, err := client.PresignPut(ctx, "my-bucket", "upload.txt", opts)
        if err != nil {
            panic(err)
        }
        fmt.Printf("Pre-signed upload URL: %s\\n", url.String())
    }

    // Use multipart upload for large files
    if caps.Multipart {
        uploadID, err := client.MultipartUpload(ctx, "my-bucket", "large-file.dat", nil)
        if err != nil {
            panic(err)
        }

        // Upload parts...
        part1, err := client.MultipartUploadPart(ctx, "my-bucket", "large-file.dat", uploadID, 1, strings.NewReader("part1"))
        if err != nil {
            panic(err)
        }

        // Complete multipart upload
        _, err = client.MultipartComplete(ctx, "my-bucket", "large-file.dat", uploadID, []string{part1})
        if err != nil {
            panic(err)
        }
    }
}
```

## DSN Reference

Omnistore uses Data Source Names (DSNs) similar to database connection strings:

### Filesystem
```
file:///path/to/storage
```

### AWS S3
```
s3://access_key:secret_key@region?bucket=mybucket&endpoint=https://s3.amazonaws.com
s3://access_key:secret_key@region  # bucket specified in operations
```

#### S3 Query Parameters:
- `bucket`: Default bucket name
- `endpoint`: Custom S3-compatible endpoint
- `force_path_style`: Use path-style URLs (true/false)
- `tls_insecure_skip_verify`: Skip TLS verification (true/false)

### Google Drive
```
gdrive://token=your_oauth_token?folder_id=root_folder_id
```

### OneDrive
```
onedrive://token=your_oauth_token?drive_id=your_drive_id
```

### Dropbox
```
dropbox://token=your_access_token
```

## Security Notes

- **Token Management**: Omnistore does not handle OAuth flows. You must provide valid access tokens obtained through your own authentication process.
- **Credential Storage**: Never hard-code credentials in your source code. Use environment variables, configuration files, or secure credential stores.
- **Path Traversal Protection**: All key names are automatically validated to prevent directory traversal attacks.
- **TLS**: Always use TLS in production. For S3-compatible services, ensure endpoints use HTTPS.
- **Least Privilege**: Configure IAM policies and API permissions with minimal required access.

## Advanced Usage

### Middleware

Omnistore supports middleware for cross-cutting concerns:

```go
import "github.com/scalland/omnistore/pkg/omnistore"

// Add logging
client = omnistore.WithLogging(logger)(client)

// Add metrics
client = omnistore.WithMetrics(metricsProvider)(client)

// Add rate limiting
client = omnistore.WithRateLimit(100.0, 10)(client) // 100 RPS, burst 10

// Add caching
client = omnistore.WithReadCache(1000, 50*1024*1024)(client) // 1000 entries, 50MB
```

### Error Handling

```go
err := client.Delete(ctx, "bucket", "key")
if err != nil {
    if omnistore.Is(err, omnistore.ErrNotFound) {
        fmt.Println("File not found")
    } else if omnistore.Is(err, omnistore.ErrUnauthorized) {
        fmt.Println("Access denied")
    } else {
        fmt.Printf("Other error: %v\\n", err)
    }
}
```

### Progress Tracking

```go
opts := &omnistore.PutOptions{
    Progress: func(transferred int64) {
        fmt.Printf("Uploaded %d bytes\\n", transferred)
    },
}

_, err := client.Put(ctx, "bucket", "large-file", reader, opts)
```

### Custom Drivers

```go
type MyDriver struct{}

func (d *MyDriver) Name() string { return "mydriver" }

func (d *MyDriver) Open(ctx context.Context, cfg any) (omnistore.Client, error) {
    // Initialize your custom client
    return &MyClient{}, nil
}

// Register your driver
func init() {
    omnistore.Register(&MyDriver{})
}
```

## Examples

See the `examples/` directory for complete working examples:
- `examples/basic/` - Basic operations with filesystem
- `examples/s3/` - AWS S3 integration
- `examples/presign/` - Pre-signed URL generation

## Contributing

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Make your changes
4. Add tests for your changes
5. Run tests: `make test`
6. Run linting: `make lint`
7. Commit your changes (`git commit -am 'Add amazing feature'`)
8. Push to the branch (`git push origin feature/amazing-feature`)
9. Open a Pull Request

## Development

```bash
# Clone the repository
git clone https://github.com/scalland/omnistore.git
cd omnistore

# Install dependencies
go mod download

# Run tests
make test

# Run linting
make lint

# Run benchmarks
make bench

# Generate coverage report
make cover
```

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Status

This library is currently in **beta**. The API is stabilizing but may have minor changes before v1.0.0. Production use is possible but be prepared for potential breaking changes in minor versions.

For API stability information, see [STATUS.md](STATUS.md).
# S3 Driver

The S3 driver provides object storage through the AWS S3 API and S3-compatible services like MinIO.

## Configuration

The driver supports configuration via DSN URL or environment variables.

### DSN Format

```
s3://[access_key_id[:secret_access_key]@]bucket[/prefix]?region=us-east-1&endpoint=http://localhost:9000
```

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `AWS_REGION` | AWS region | `us-east-1` |
| `AWS_ACCESS_KEY_ID` | AWS access key ID | |
| `AWS_SECRET_ACCESS_KEY` | AWS secret access key | |
| `AWS_SESSION_TOKEN` | AWS session token (optional) | |
| `AWS_ENDPOINT_URL` | Custom S3 endpoint (for MinIO, etc.) | |
| `AWS_S3_FORCE_PATH_STYLE` | Force path-style addressing | `false` |
| `TLS_INSECURE_SKIP_VERIFY` | Skip TLS certificate verification | `false` |

## Local MinIO Setup

### Using Docker

```bash
# Start MinIO server
docker run -d \
  --name minio \
  -p 9000:9000 \
  -p 9001:9001 \
  -e MINIO_ROOT_USER=minioadmin \
  -e MINIO_ROOT_PASSWORD=minioadmin \
  quay.io/minio/minio server /data --console-address ":9001"

# Create a test bucket
docker exec minio mc mb /data/test-bucket
```

### Environment Variables for MinIO

```bash
export AWS_REGION=us-east-1
export AWS_ACCESS_KEY_ID=minioadmin
export AWS_SECRET_ACCESS_KEY=minioadmin
export AWS_ENDPOINT_URL=http://localhost:9000
export AWS_S3_FORCE_PATH_STYLE=true
export TLS_INSECURE_SKIP_VERIFY=true
```

### Testing with MinIO

```go
package main

import (
    "context"
    "log"
    "strings"

    "github.com/scalland/omnistore/pkg/omnistore"
    _ "github.com/scalland/omnistore/drivers/s3"
)

func main() {
    // Using DSN
    dsn := "s3://minioadmin:minioadmin@test-bucket?region=us-east-1&endpoint=http://localhost:9000&force_path_style=true"

    client, err := omnistore.Open(dsn)
    if err != nil {
        log.Fatal(err)
    }

    // Test operations
    ctx := context.Background()

    // Put object
    err = client.Put(ctx, "test.txt", strings.NewReader("Hello MinIO!"), nil)
    if err != nil {
        log.Fatal(err)
    }

    // Get object
    rc, _, err := client.Get(ctx, "test.txt")
    if err != nil {
        log.Fatal(err)
    }
    defer rc.Close()

    log.Println("Successfully connected to MinIO!")
}
```

## Features

- Full AWS S3 API compatibility
- Support for custom endpoints (MinIO, Ceph, etc.)
- Path-style and virtual-hosted-style addressing
- Content-Type detection and custom metadata
- Checksums (MD5, SHA256)
- Multipart uploads for large objects
- Presigned URLs for secure access
- List operations with prefixes and delimiters
- Server-side copy operations

## Error Handling

The driver maps AWS S3 errors to omnistore sentinel errors:

- `NoSuchKey` → `omnistore.ErrNotFound`
- `BucketAlreadyExists` → `omnistore.ErrAlreadyExists`
- `AccessDenied` → `omnistore.ErrPermission`
- Network errors → `omnistore.ErrTemporary` (retryable)
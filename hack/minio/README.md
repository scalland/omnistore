# MinIO Local Development Setup

This directory contains Docker Compose configuration for running a local MinIO instance for testing omnistore's S3 driver.

## Quick Start

1. **Start MinIO**:
```bash
cd hack/minio
docker-compose up -d
```

2. **Verify MinIO is running**:
```bash
curl http://localhost:9000/minio/health/live
```

3. **Access MinIO Console**:
   - URL: http://localhost:9001
   - Username: `minioadmin`
   - Password: `minioadmin`

## Environment Variables

Set these environment variables for omnistore S3 driver testing:

```bash
export OMNISTORE_S3_ENDPOINT=http://localhost:9000
export OMNISTORE_S3_ACCESS_KEY=minioadmin
export OMNISTORE_S3_SECRET_KEY=minioadmin
export OMNISTORE_S3_REGION=us-east-1
export OMNISTORE_S3_BUCKET=test-bucket
export OMNISTORE_S3_FORCE_PATH_STYLE=true
export OMNISTORE_S3_TLS_INSECURE_SKIP_VERIFY=true
```

Or create a `.env` file:
```bash
# .env
OMNISTORE_S3_ENDPOINT=http://localhost:9000
OMNISTORE_S3_ACCESS_KEY=minioadmin
OMNISTORE_S3_SECRET_KEY=minioadmin
OMNISTORE_S3_REGION=us-east-1
OMNISTORE_S3_BUCKET=test-bucket
OMNISTORE_S3_FORCE_PATH_STYLE=true
OMNISTORE_S3_TLS_INSECURE_SKIP_VERIFY=true
```

## Example DSNs

### Admin User (Full Access)
```
s3://minioadmin:minioadmin@us-east-1?endpoint=http://localhost:9000&force_path_style=true&tls_insecure_skip_verify=true
```

### Test User (Limited Access)
```
s3://testuser:testpass123@us-east-1?endpoint=http://localhost:9000&force_path_style=true&tls_insecure_skip_verify=true
```

## Testing with omnistore

### Using the CLI
```bash
# Build the CLI
go build -o objcli ./cmd/objcli

# Test basic operations
./objcli put --dsn "s3://minioadmin:minioadmin@us-east-1?endpoint=http://localhost:9000&force_path_style=true" \
  --bucket test-bucket --key hello.txt --file README.md

./objcli list --dsn "s3://minioadmin:minioadmin@us-east-1?endpoint=http://localhost:9000&force_path_style=true" \
  --bucket test-bucket

./objcli get --dsn "s3://minioadmin:minioadmin@us-east-1?endpoint=http://localhost:9000&force_path_style=true" \
  --bucket test-bucket --key hello.txt

./objcli delete --dsn "s3://minioadmin:minioadmin@us-east-1?endpoint=http://localhost:9000&force_path_style=true" \
  --bucket test-bucket --key hello.txt
```

### Using Go Code

```go
package main

import (
    "context"
    "fmt"
    "strings"

    "github.com/scalland/omnistore/pkg/omnistore"
    _ "github.com/scalland/omnistore/drivers/s3"
)

func main() {
    ctx := context.Background()

    // Connect to local MinIO
    dsn := "s3://minioadmin:minioadmin@us-east-1?endpoint=http://localhost:9000&force_path_style=true&tls_insecure_skip_verify=true"
    client, err := omnistore.OpenFromDSN(ctx, dsn)
    if err != nil {
        panic(err)
    }

    // Test basic operations
    bucket := "test-bucket"
    key := "example.txt"
    content := strings.NewReader("Hello, MinIO!")

    // Upload
    meta, err := client.Put(ctx, bucket, key, content, nil)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Uploaded %d bytes\n", meta.Size)

    // Download
    reader, meta, err := client.Get(ctx, bucket, key)
    if err != nil {
        panic(err)
    }
    defer reader.Close()

    data := make([]byte, meta.Size)
    reader.Read(data)
    fmt.Printf("Downloaded: %s\n", string(data))

    // List
    page, err := client.List(ctx, bucket, &omnistore.ListOptions{})
    if err != nil {
        panic(err)
    }

    for _, obj := range page.Objects {
        fmt.Printf("Object: %s (%d bytes)\n", obj.Key, obj.Size)
    }

    // Test presigning (S3 feature)
    caps := client.Caps()
    if caps.Presign {
        opts := &omnistore.PresignOptions{
            Method: "GET",
            Expiry: 15 * time.Minute,
        }
        url, err := client.PresignGet(ctx, bucket, key, opts)
        if err != nil {
            panic(err)
        }
        fmt.Printf("Pre-signed URL: %s\n", url.String())
    }

    // Clean up
    err = client.Delete(ctx, bucket, key)
    if err != nil {
        panic(err)
    }
    fmt.Println("Cleaned up")
}
```

## Running Integration Tests

### Manual Testing
```bash
# Start MinIO
./hack/minio/up.sh

# Run S3 driver tests
go test -v ./drivers/s3/... -tags=integration

# Stop MinIO
./hack/minio/down.sh
```

### Automated Testing
```bash
# Run with environment variables
OMNISTORE_S3_ENDPOINT=http://localhost:9000 \
OMNISTORE_S3_ACCESS_KEY=minioadmin \
OMNISTORE_S3_SECRET_KEY=minioadmin \
OMNISTORE_S3_FORCE_PATH_STYLE=true \
go test -v ./drivers/s3/...
```

## Bucket Configuration

The setup creates two buckets:

### test-bucket (Private)
- Access: Authenticated users only
- Use for: General testing, private file operations
- Permissions: Read/Write for authenticated users

### public-bucket (Public)
- Access: Public read access
- Use for: Testing public file sharing, CDN-like usage
- Permissions: Public read, authenticated write

## Advanced Configuration

### Custom Bucket Policies

Create a custom bucket with specific policies:
```bash
# Connect to MinIO
docker exec -it omnistore-mc /bin/sh

# Create bucket with custom policy
mc mb local/custom-bucket
mc policy set download local/custom-bucket
```

### User Management

Add users with specific permissions:
```bash
# Add a read-only user
mc admin user add local readonly readonly123
mc admin policy set local readonly user=readonly

# Add a write-only user
mc admin user add local writeonly writeonly123
mc admin policy set local writeonly user=writeonly
```

### SSL/TLS Setup

For testing with TLS:

1. Generate certificates:
```bash
mkdir -p certs
openssl req -new -x509 -days 365 -nodes \
  -out certs/public.crt \
  -keyout certs/private.key \
  -subj "/C=US/ST=CA/L=San Francisco/O=Test/CN=localhost"
```

2. Update docker-compose.yml:
```yaml
services:
  minio:
    environment:
      MINIO_ROOT_USER: minioadmin
      MINIO_ROOT_PASSWORD: minioadmin
    volumes:
      - ./certs:/root/.minio/certs
    ports:
      - "9000:9000"
```

3. Update DSN:
```
s3://minioadmin:minioadmin@us-east-1?endpoint=https://localhost:9000&force_path_style=true
```

## Troubleshooting

### Connection Issues

1. **Check MinIO is running**:
```bash
docker-compose ps
curl http://localhost:9000/minio/health/live
```

2. **Check logs**:
```bash
docker-compose logs minio
```

3. **Reset everything**:
```bash
docker-compose down -v
docker-compose up -d
```

### Permission Issues

1. **Verify credentials**:
```bash
docker exec -it omnistore-mc mc admin info local
```

2. **Check bucket permissions**:
```bash
docker exec -it omnistore-mc mc ls local/
docker exec -it omnistore-mc mc policy list local/test-bucket
```

### Network Issues

1. **Test connectivity**:
```bash
curl -v http://localhost:9000/
```

2. **Check Docker networking**:
```bash
docker network ls
docker-compose exec minio netstat -tulpn
```

## Cleaning Up

### Stop services:
```bash
docker-compose down
```

### Remove volumes (deletes all data):
```bash
docker-compose down -v
```

### Remove images:
```bash
docker-compose down --rmi all
```

## Scripts

The following convenience scripts are provided:

### up.sh
```bash
#!/bin/bash
set -e
echo "Starting MinIO for omnistore development..."
docker-compose up -d
echo "Waiting for MinIO to be ready..."
sleep 10
curl -f http://localhost:9000/minio/health/live
echo "MinIO is ready!"
echo "Console: http://localhost:9001 (minioadmin/minioadmin)"
```

### down.sh
```bash
#!/bin/bash
echo "Stopping MinIO..."
docker-compose down
echo "MinIO stopped"
```

### reset.sh
```bash
#!/bin/bash
echo "Resetting MinIO (this will delete all data)..."
docker-compose down -v
docker-compose up -d
sleep 10
curl -f http://localhost:9000/minio/health/live
echo "MinIO reset complete"
```

## Integration with CI/CD

For GitHub Actions or other CI systems:

```yaml
services:
  minio:
    image: minio/minio:latest
    ports:
      - 9000:9000
    env:
      MINIO_ROOT_USER: minioadmin
      MINIO_ROOT_PASSWORD: minioadmin
    options: >-
      --health-cmd "curl -f http://localhost:9000/minio/health/live"
      --health-interval 30s
      --health-timeout 20s
      --health-retries 3
    volumes:
      - /tmp/minio-data:/data
    cmd: server /data --console-address ":9001"
```

## References

- [MinIO Documentation](https://min.io/docs/)
- [MinIO Docker Hub](https://hub.docker.com/r/minio/minio)
- [AWS S3 Compatibility](https://docs.min.io/docs/aws-s3-compatibility.html)
- [MinIO Client Guide](https://docs.min.io/docs/minio-client-complete-guide.html)
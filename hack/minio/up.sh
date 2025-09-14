#!/bin/bash
set -e

echo "Starting MinIO for omnistore development..."
cd "$(dirname "$0")"

# Start services
docker-compose up -d

echo "Waiting for MinIO to be ready..."
timeout=60
counter=0

while [ $counter -lt $timeout ]; do
    if curl -sf http://localhost:9000/minio/health/live > /dev/null 2>&1; then
        break
    fi

    counter=$((counter + 1))
    sleep 1

    if [ $((counter % 10)) -eq 0 ]; then
        echo "Still waiting for MinIO... ($counter/$timeout seconds)"
    fi
done

if [ $counter -eq $timeout ]; then
    echo "ERROR: MinIO failed to start within $timeout seconds"
    docker-compose logs minio
    exit 1
fi

echo "MinIO is ready!"
echo ""
echo "Services:"
echo "  API Server: http://localhost:9000"
echo "  Console:    http://localhost:9001"
echo ""
echo "Credentials:"
echo "  Username: minioadmin"
echo "  Password: minioadmin"
echo ""
echo "Test DSN:"
echo "  s3://minioadmin:minioadmin@us-east-1?endpoint=http://localhost:9000&force_path_style=true&tls_insecure_skip_verify=true"
echo ""
echo "Use './down.sh' to stop"
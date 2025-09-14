#!/bin/bash
set -e

echo "⚠️  WARNING: This will delete ALL MinIO data!"
echo "Press Ctrl+C to cancel, or wait 5 seconds to continue..."

for i in {5..1}; do
    echo "Resetting in $i seconds..."
    sleep 1
done

echo ""
echo "Resetting MinIO (deleting all data)..."
cd "$(dirname "$0")"

# Stop and remove volumes
docker-compose down -v

echo "Starting fresh MinIO instance..."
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

echo "MinIO reset complete!"
echo ""
echo "Fresh MinIO instance is ready with clean buckets:"
echo "  - test-bucket (private)"
echo "  - public-bucket (public read)"
echo ""
echo "Console: http://localhost:9001 (minioadmin/minioadmin)"
#!/bin/bash
set -e

echo "Stopping MinIO..."
cd "$(dirname "$0")"

docker-compose down

echo "MinIO stopped successfully"
echo "Note: Data is preserved. Use './reset.sh' to remove all data."
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"
	// Note: S3 driver import commented out since AWS SDK deps aren't in go.mod yet
	// _ "github.com/scalland/omnistore/drivers/s3" // Register S3 driver
)

func main() {
	ctx := context.Background()

	// S3 configuration from environment variables
	// Set these environment variables to run this example:
	// AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_REGION
	accessKeyID := os.Getenv("AWS_ACCESS_KEY_ID")
	secretAccessKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
	region := os.Getenv("AWS_REGION")
	bucketName := os.Getenv("S3_BUCKET")

	if accessKeyID == "" || secretAccessKey == "" || region == "" || bucketName == "" {
		fmt.Printf("⚠️  S3 Presign Example\n\n")
		fmt.Printf("This example demonstrates presigned URLs with S3.\n")
		fmt.Printf("To run this example, set the following environment variables:\n")
		fmt.Printf("  AWS_ACCESS_KEY_ID=your-access-key-id\n")
		fmt.Printf("  AWS_SECRET_ACCESS_KEY=your-secret-access-key\n")
		fmt.Printf("  AWS_REGION=us-east-1\n")
		fmt.Printf("  S3_BUCKET=your-bucket-name\n\n")
		fmt.Printf("For MinIO (S3-compatible), also set:\n")
		fmt.Printf("  S3_ENDPOINT=http://localhost:9000\n\n")
		fmt.Printf("Example DSN formats:\n")
		fmt.Printf("  s3://your-bucket?region=us-east-1\n")
		fmt.Printf("  s3://your-bucket?region=us-east-1&endpoint=http://localhost:9000&force_path_style=true\n\n")
		os.Exit(1)
	}

	// Build DSN for S3
	dsn := fmt.Sprintf("s3://%s?region=%s", bucketName, region)

	// Add endpoint if specified (for MinIO compatibility)
	if endpoint := os.Getenv("S3_ENDPOINT"); endpoint != "" {
		dsn += "&endpoint=" + endpoint + "&force_path_style=true"
	}

	fmt.Printf("🔗 Omnistore Presign Example\n")
	fmt.Printf("Using DSN: %s\n", dsn)
	fmt.Printf("Bucket: %s\n\n", bucketName)

	// Open client from DSN
	client, err := omnistore.OpenFromDSN(ctx, dsn)
	if err != nil {
		log.Fatalf("Failed to open S3 client: %v", err)
	}

	key := "presign-example/test-file.txt"
	content := "This file was uploaded using a presigned URL!"

	// 1. Put an object first
	fmt.Printf("1. Put test object...\n")
	_, err = client.Put(ctx, bucketName, key, strings.NewReader(content), nil)
	if err != nil {
		log.Fatalf("Failed to put object: %v", err)
	}
	fmt.Printf("✓ Put %s\n\n", key)

	// 2. Generate presigned URL for GET (download)
	fmt.Printf("2. Generate presigned URL for GET (download)...\n")
	getURL, err := client.PresignGet(ctx, bucketName, key, &omnistore.PresignOptions{
		Expiry: 1 * time.Hour,
	})
	if err != nil {
		log.Fatalf("Failed to generate presigned GET URL: %v", err)
	}
	fmt.Printf("✓ Presigned GET URL (valid for 1 hour):\n%s\n\n", getURL)

	// 3. Generate presigned URL for PUT (upload)
	fmt.Printf("3. Generate presigned URL for PUT (upload)...\n")
	uploadKey := "presign-example/uploaded-via-presign.txt"
	putURL, err := client.PresignPut(ctx, bucketName, uploadKey, &omnistore.PresignOptions{
		Expiry: 30 * time.Minute,
	})
	if err != nil {
		log.Fatalf("Failed to generate presigned PUT URL: %v", err)
	}
	fmt.Printf("✓ Presigned PUT URL for key %s (valid for 30 minutes):\n%s\n\n", uploadKey, putURL)

	// 4. Show how to use presigned URLs
	fmt.Printf("4. Using presigned URLs...\n")
	fmt.Printf("You can use these URLs with any HTTP client:\n\n")

	fmt.Printf("Download the file:\n")
	fmt.Printf("  curl \"%s\"\n\n", getURL)

	fmt.Printf("Upload a new file:\n")
	fmt.Printf("  curl -X PUT -d \"New content\" \"%s\"\n\n", putURL)

	// 5. Generate presigned URL with custom headers
	fmt.Printf("5. Generate presigned URL with custom content type...\n")
	jsonKey := "presign-example/data.json"
	jsonPutURL, err := client.PresignPut(ctx, bucketName, jsonKey, &omnistore.PresignOptions{
		Expiry: 1 * time.Hour,
		Headers: map[string]string{
			"Content-Type": "application/json",
		},
	})
	if err != nil {
		log.Fatalf("Failed to generate presigned PUT URL with headers: %v", err)
	}
	fmt.Printf("✓ Presigned PUT URL with Content-Type header:\n%s\n\n", jsonPutURL)

	fmt.Printf("Upload JSON data:\n")
	fmt.Printf("  curl -X PUT -H \"Content-Type: application/json\" -d '{\"message\":\"Hello from presigned upload\"}' \"%s\"\n\n", jsonPutURL)

	// 6. Show basic multipart upload
	fmt.Printf("6. Basic multipart upload example...\n")
	largeFileKey := "presign-example/large-file.bin"

	// Start multipart upload
	uploadID, err := client.MultipartUpload(ctx, bucketName, largeFileKey, nil)
	if err != nil {
		log.Fatalf("Failed to create multipart upload: %v", err)
	}
	fmt.Printf("✓ Created multipart upload: %s\n", uploadID)

	// Abort the multipart upload since this is just an example
	err = client.MultipartAbort(ctx, bucketName, largeFileKey, uploadID)
	if err != nil {
		log.Printf("Warning: Failed to abort multipart upload: %v", err)
	} else {
		fmt.Printf("✓ Aborted multipart upload\n")
	}

	fmt.Printf("\n🎉 Presign example completed successfully!\n")
	fmt.Printf("\n💡 Tips:\n")
	fmt.Printf("  - Presigned URLs allow secure, temporary access to S3 objects\n")
	fmt.Printf("  - Use shorter expiration times for better security\n")
	fmt.Printf("  - Presigned URLs work with any HTTP client (curl, browser, etc.)\n")
	fmt.Printf("  - For large files, use multipart uploads with presigned part URLs\n")
}

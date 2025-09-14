package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	_ "github.com/scalland/omnistore/drivers/filesystem" // Register filesystem driver
	"github.com/scalland/omnistore/pkg/omnistore"
)

func main() {
	ctx := context.Background()

	// Create a temporary directory for the example
	tmpDir := "/tmp/omnistore-basic-example"
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		log.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Open client from DSN (filesystem driver)
	dsn := fmt.Sprintf("file:///%s", tmpDir)
	client, err := omnistore.OpenFromDSN(ctx, dsn)
	if err != nil {
		log.Fatalf("Failed to open client: %v", err)
	}

	bucket := "example-bucket"

	fmt.Printf("🗂️  Omnistore Basic Example\n")
	fmt.Printf("Using DSN: %s\n", dsn)
	fmt.Printf("Bucket: %s\n\n", bucket)

	// 1. Put a string as an object
	fmt.Printf("1. Put string object...\n")
	content := "Hello, Omnistore! This is example content."
	key := "example/hello.txt"

	meta, err := client.Put(ctx, bucket, key, strings.NewReader(content), nil)
	if err != nil {
		log.Fatalf("Failed to put object: %v", err)
	}
	fmt.Printf("✓ Put %s (size: %d bytes)\n\n", key, meta.Size)

	// 2. Stat the object to get metadata
	fmt.Printf("2. Stat object...\n")
	meta, err = client.Stat(ctx, bucket, key)
	if err != nil {
		log.Fatalf("Failed to stat object: %v", err)
	}
	fmt.Printf("✓ Object metadata:\n")
	fmt.Printf("  Key: %s\n", key)
	fmt.Printf("  Size: %d bytes\n", meta.Size)
	fmt.Printf("  Modified: %s\n", meta.LastModified.Format(time.RFC3339))
	if meta.ETag != "" {
		fmt.Printf("  ETag: %s\n", meta.ETag)
	}
	fmt.Printf("\n")

	// 3. Get the object back
	fmt.Printf("3. Get object...\n")
	reader, meta, err := client.Get(ctx, bucket, key)
	if err != nil {
		log.Fatalf("Failed to get object: %v", err)
	}
	defer reader.Close()

	buf := make([]byte, meta.Size)
	n, err := reader.Read(buf)
	if err != nil && err.Error() != "EOF" {
		log.Fatalf("Failed to read object: %v", err)
	}
	retrievedContent := string(buf[:n])
	fmt.Printf("✓ Retrieved content: %q\n\n", retrievedContent)

	// 4. Put a few more objects for listing
	fmt.Printf("4. Put additional objects for listing...\n")
	objects := map[string]string{
		"example/file1.txt":        "Content of file 1",
		"example/file2.txt":        "Content of file 2",
		"example/subdir/file3.txt": "Content of file 3",
		"other/file4.txt":          "Content in other directory",
	}

	for objKey, objContent := range objects {
		_, err := client.Put(ctx, bucket, objKey, strings.NewReader(objContent), nil)
		if err != nil {
			log.Fatalf("Failed to put object %s: %v", objKey, err)
		}
		fmt.Printf("✓ Put %s\n", objKey)
	}
	fmt.Printf("\n")

	// 5. List all objects
	fmt.Printf("5. List all objects...\n")
	objects_list, err := client.List(ctx, bucket, nil)
	if err != nil {
		log.Fatalf("Failed to list objects: %v", err)
	}
	fmt.Printf("✓ Found %d objects:\n", len(objects_list.Objects))
	for _, obj := range objects_list.Objects {
		fmt.Printf("  - %s (%d bytes)\n", obj.Custom["key"], obj.Size)
	}
	fmt.Printf("\n")

	// 6. List objects with prefix
	fmt.Printf("6. List objects with prefix 'example/'...\n")
	prefixList, err := client.List(ctx, bucket, &omnistore.ListOptions{
		Prefix: "example/",
	})
	if err != nil {
		log.Fatalf("Failed to list objects with prefix: %v", err)
	}
	fmt.Printf("✓ Found %d objects with prefix 'example/':\n", len(prefixList.Objects))
	for _, obj := range prefixList.Objects {
		fmt.Printf("  - %s (%d bytes)\n", obj.Custom["key"], obj.Size)
	}
	fmt.Printf("\n")

	// 7. Delete an object
	fmt.Printf("7. Delete object...\n")
	deleteKey := "example/file1.txt"
	err = client.Delete(ctx, bucket, deleteKey)
	if err != nil {
		log.Fatalf("Failed to delete object: %v", err)
	}
	fmt.Printf("✓ Deleted %s\n\n", deleteKey)

	// 8. Verify deletion by trying to stat
	fmt.Printf("8. Verify deletion...\n")
	_, err = client.Stat(ctx, bucket, deleteKey)
	if omnistore.Is(err, omnistore.ErrNotFound) {
		fmt.Printf("✓ Object %s confirmed deleted (not found)\n\n", deleteKey)
	} else if err != nil {
		log.Fatalf("Unexpected error statting deleted object: %v", err)
	} else {
		log.Fatalf("Expected object to be deleted but it still exists")
	}

	// 9. List final objects
	fmt.Printf("9. List final objects...\n")
	finalList, err := client.List(ctx, bucket, nil)
	if err != nil {
		log.Fatalf("Failed to list final objects: %v", err)
	}
	fmt.Printf("✓ Final object count: %d\n", len(finalList.Objects))
	for _, obj := range finalList.Objects {
		fmt.Printf("  - %s (%d bytes)\n", obj.Custom["key"], obj.Size)
	}

	// 10. Demonstrate capability-based behavior
	fmt.Printf("10. Check driver capabilities...\n")
	caps := client.Caps()
	fmt.Printf("✓ Driver capabilities:\n")
	fmt.Printf("  - Presign: %v\n", caps.Presign)
	fmt.Printf("  - Multipart: %v\n", caps.Multipart)
	fmt.Printf("  - ServerSideCopy: %v\n", caps.ServerSideCopy)
	fmt.Printf("  - Metadata: %v\n", caps.Metadata)

	// Branch behavior based on capabilities
	if caps.Presign {
		fmt.Printf("✓ This driver supports presigned URLs\n")
		// Could demonstrate presigning here
	} else {
		fmt.Printf("⚠ This driver does not support presigned URLs\n")
	}

	if caps.Multipart {
		fmt.Printf("✓ This driver supports multipart uploads for large files\n")
	} else {
		fmt.Printf("⚠ This driver uses simple uploads only\n")
	}

	fmt.Printf("\n🎉 Basic example completed successfully!\n")
}

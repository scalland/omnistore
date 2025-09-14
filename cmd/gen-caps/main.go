// Command gen-caps generates a capability matrix documentation table
// by importing all drivers and examining their capabilities.
package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/scalland/omnistore/pkg/omnistore"

	// Import all drivers to register them
	_ "github.com/scalland/omnistore/drivers/dropbox"
	_ "github.com/scalland/omnistore/drivers/filesystem"
	_ "github.com/scalland/omnistore/drivers/gdrive"
	_ "github.com/scalland/omnistore/drivers/onedrive"
	_ "github.com/scalland/omnistore/drivers/s3"
)

// capabilityInfo holds information about a specific capability
type capabilityInfo struct {
	name        string
	description string
}

// All possible capabilities we want to document
var capabilities = []capabilityInfo{
	{"Put", "Upload objects to storage"},
	{"Get", "Download objects from storage"},
	{"Stat", "Get object metadata"},
	{"Delete", "Delete objects from storage"},
	{"List", "List objects with pagination"},
	{"PresignGet", "Generate pre-signed GET URLs"},
	{"PresignPut", "Generate pre-signed PUT URLs"},
	{"MultipartUpload", "Support for multipart uploads"},
	{"ServerSideEncryption", "Built-in server-side encryption"},
	{"ProgressCallbacks", "Progress tracking during uploads"},
	{"Checksums", "Checksum validation"},
	{"ConditionalWrites", "Conditional operations (if-none-match, etc)"},
	{"Metadata", "Custom object metadata support"},
}

// driverInfo holds information about a driver and its capabilities
type driverInfo struct {
	name         string
	capabilities map[string]bool
	notes        string
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		fmt.Println("Usage: gen-caps")
		fmt.Println("Generates a capability matrix for all registered omnistore drivers.")
		fmt.Println()
		fmt.Println("Output is written to stdout as markdown table format.")
		os.Exit(0)
	}

	drivers := analyzeDrivers()
	generateMarkdownTable(drivers)
}

// analyzeDrivers examines all registered drivers and their capabilities
func analyzeDrivers() []driverInfo {
	driverNames := omnistore.ListDrivers()
	sort.Strings(driverNames)

	var drivers []driverInfo

	for _, name := range driverNames {
		driver := driverInfo{
			name:         name,
			capabilities: make(map[string]bool),
		}

		// Try to create a client to examine capabilities
		client, caps, notes := examineDriver(name)
		if client != nil {
			// Basic operations - all drivers should support these
			driver.capabilities["Put"] = true
			driver.capabilities["Get"] = true
			driver.capabilities["Stat"] = true
			driver.capabilities["Delete"] = true
			driver.capabilities["List"] = true

			// Check capabilities
			if caps != nil {
				driver.capabilities["PresignGet"] = caps.Presign
				driver.capabilities["PresignPut"] = caps.Presign
				driver.capabilities["MultipartUpload"] = caps.Multipart
				driver.capabilities["ServerSideEncryption"] = false // Not in core capabilities
			}

			// These are always supported in our implementation
			driver.capabilities["ProgressCallbacks"] = true
			driver.capabilities["Checksums"] = true
			driver.capabilities["ConditionalWrites"] = true
			driver.capabilities["Metadata"] = true
		}

		driver.notes = notes
		drivers = append(drivers, driver)
	}

	return drivers
}

// examineDriver tries to create a driver instance and examine its capabilities
func examineDriver(driverName string) (omnistore.Client, *omnistore.Capabilities, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var config interface{}
	var notes string

	// Provide dummy configuration for each driver type
	switch driverName {
	case "filesystem":
		config = map[string]string{
			"root": "/tmp",
		}
		notes = "Local filesystem storage"

	case "s3":
		config = map[string]string{
			"region":     "us-east-1",
			"bucket":     "test-bucket",
			"access_key": "dummy-key",
			"secret_key": "dummy-secret",
		}
		notes = "AWS S3 and S3-compatible storage (MinIO, etc.)"

	case "gdrive":
		config = map[string]string{
			"token": "dummy-token",
		}
		notes = "Google Drive API; requires OAuth token"

	case "onedrive":
		config = map[string]string{
			"token": "dummy-token",
		}
		notes = "Microsoft OneDrive API; requires OAuth token"

	case "dropbox":
		config = map[string]string{
			"token": "dummy-token",
		}
		notes = "Dropbox API; requires App token"

	default:
		notes = "Unknown driver configuration"
	}

	// Try to open the driver (this may fail, but that's OK for capability analysis)
	client, err := omnistore.Open(ctx, driverName, config)
	if err != nil {
		// Even if we can't create a client, we can still document the driver
		notes += fmt.Sprintf(" (config error: %v)", err)
		return nil, nil, notes
	}

	// Get capabilities if the client supports it
	var caps *omnistore.Capabilities
	if capClient, ok := client.(interface{ Caps() omnistore.Capabilities }); ok {
		c := capClient.Caps()
		caps = &c
	}

	return client, caps, notes
}

// generateMarkdownTable outputs the capability matrix as a markdown table
func generateMarkdownTable(drivers []driverInfo) {
	fmt.Println("# Omnistore Driver Capability Matrix")
	fmt.Println()
	fmt.Printf("Generated on: %s\n", time.Now().Format("2006-01-02 15:04:05 UTC"))
	fmt.Println()
	fmt.Println("This table shows the capabilities supported by each omnistore driver.")
	fmt.Println()

	// Table header
	fmt.Print("| Driver |")
	for _, cap := range capabilities {
		fmt.Printf(" %s |", cap.name)
	}
	fmt.Print(" Notes |\n")

	// Table separator
	fmt.Print("|--------|")
	for range capabilities {
		fmt.Print("--------|")
	}
	fmt.Print("-------|\n")

	// Table rows
	for _, driver := range drivers {
		fmt.Printf("| **%s** |", driver.name)

		for _, cap := range capabilities {
			supported := driver.capabilities[cap.name]
			if supported {
				fmt.Print(" ✅ |")
			} else {
				fmt.Print(" ❌ |")
			}
		}

		// Notes column
		notes := driver.notes
		if notes == "" {
			notes = "-"
		}
		fmt.Printf(" %s |\n", notes)
	}

	fmt.Println()

	// Legend
	fmt.Println("## Legend")
	fmt.Println()
	fmt.Println("- ✅ = Supported")
	fmt.Println("- ❌ = Not supported or not applicable")
	fmt.Println()

	// Capability descriptions
	fmt.Println("## Capability Descriptions")
	fmt.Println()
	for _, cap := range capabilities {
		fmt.Printf("- **%s**: %s\n", cap.name, cap.description)
	}
	fmt.Println()

	// Additional notes
	fmt.Println("## Notes")
	fmt.Println()
	fmt.Println("- All drivers support basic CRUD operations (Put, Get, Stat, Delete, List)")
	fmt.Println("- Progress callbacks and metadata support are implemented at the omnistore level")
	fmt.Println("- Presigned URL support varies by cloud provider capabilities")
	fmt.Println("- Server-side encryption availability depends on the storage backend")
	fmt.Println("- Some features may require specific configuration or credentials to function")
	fmt.Println()

	// Usage examples
	fmt.Println("## Driver Usage Examples")
	fmt.Println()
	fmt.Println("### File System")
	fmt.Println("```go")
	fmt.Println(`client, err := omnistore.Open(ctx, "filesystem", map[string]string{`)
	fmt.Println(`    "root": "/path/to/storage",`)
	fmt.Println(`})`)
	fmt.Println("```")
	fmt.Println()

	fmt.Println("### Amazon S3")
	fmt.Println("```go")
	fmt.Println(`client, err := omnistore.Open(ctx, "s3", map[string]string{`)
	fmt.Println(`    "region": "us-east-1",`)
	fmt.Println(`    "bucket": "my-bucket",`)
	fmt.Println(`    "access_key": "AKIAIOSFODNN7EXAMPLE",`)
	fmt.Println(`    "secret_key": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",`)
	fmt.Println(`})`)
	fmt.Println("```")
	fmt.Println()

	fmt.Println("### Google Drive")
	fmt.Println("```go")
	fmt.Println(`client, err := omnistore.Open(ctx, "gdrive", map[string]string{`)
	fmt.Println(`    "token": "ya29.your-oauth-token",`)
	fmt.Println(`})`)
	fmt.Println("```")
	fmt.Println()

	fmt.Println("### Microsoft OneDrive")
	fmt.Println("```go")
	fmt.Println(`client, err := omnistore.Open(ctx, "onedrive", map[string]string{`)
	fmt.Println(`    "token": "your-oauth-token",`)
	fmt.Println(`})`)
	fmt.Println("```")
	fmt.Println()

	fmt.Println("### Dropbox")
	fmt.Println("```go")
	fmt.Println(`client, err := omnistore.Open(ctx, "dropbox", map[string]string{`)
	fmt.Println(`    "token": "your-access-token",`)
	fmt.Println(`})`)
	fmt.Println("```")
}

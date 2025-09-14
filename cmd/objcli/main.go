package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	_ "github.com/scalland/omnistore/drivers/filesystem"
	"github.com/scalland/omnistore/pkg/omnistore"
)

var (
	dsn    string
	bucket string
	key    string
	file   string
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:   "objcli",
	Short: "Object storage CLI using omnistore",
	Long: `A command line interface for object storage operations using the omnistore library.
Supports multiple storage backends including filesystem, S3, Google Drive, OneDrive, and Dropbox.`,
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&dsn, "dsn", "", "Data Source Name (e.g., file:///tmp, s3://access:secret@us-east-1)")
	rootCmd.PersistentFlags().StringVar(&bucket, "bucket", "", "Bucket/container name")

	// Add commands
	rootCmd.AddCommand(putCmd)
	rootCmd.AddCommand(getCmd)
	rootCmd.AddCommand(statCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(deleteCmd)
	rootCmd.AddCommand(presignCmd)
}

func getClient() (omnistore.Client, error) {
	if dsn == "" {
		return nil, fmt.Errorf("--dsn flag is required")
	}

	ctx := context.Background()
	client, err := omnistore.OpenFromDSN(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open client: %w", err)
	}

	return client, nil
}

var putCmd = &cobra.Command{
	Use:   "put --key <key> --file <file>",
	Short: "Upload an object",
	Long:  "Upload a file to the object store",
	RunE: func(cmd *cobra.Command, args []string) error {
		if bucket == "" || key == "" || file == "" {
			return fmt.Errorf("--bucket, --key, and --file flags are required")
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		ctx := context.Background()
		meta, err := omnistore.PutFile(ctx, client, bucket, key, file, nil)
		if err != nil {
			return fmt.Errorf("failed to put object: %w", err)
		}

		fmt.Printf("✓ Uploaded %s to %s/%s (%d bytes)\n", file, bucket, key, meta.Size)
		return nil
	},
}

var getCmd = &cobra.Command{
	Use:   "get --key <key> [--file <output-file>]",
	Short: "Download an object",
	Long:  "Download an object from the store, either to a file or stdout",
	RunE: func(cmd *cobra.Command, args []string) error {
		if bucket == "" || key == "" {
			return fmt.Errorf("--bucket and --key flags are required")
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		ctx := context.Background()

		if file != "" {
			// Download to file
			meta, err := omnistore.GetFile(ctx, client, bucket, key, file)
			if err != nil {
				return fmt.Errorf("failed to get object: %w", err)
			}
			fmt.Printf("✓ Downloaded %s/%s to %s (%d bytes)\n", bucket, key, file, meta.Size)
		} else {
			// Download to stdout
			data, meta, err := omnistore.GetBytes(ctx, client, bucket, key)
			if err != nil {
				return fmt.Errorf("failed to get object: %w", err)
			}
			fmt.Printf("%s", data)
			fmt.Fprintf(os.Stderr, "\n--- Downloaded %d bytes from %s/%s ---\n", meta.Size, bucket, key)
		}

		return nil
	},
}

var statCmd = &cobra.Command{
	Use:   "stat --key <key>",
	Short: "Get object metadata",
	Long:  "Retrieve metadata about an object without downloading it",
	RunE: func(cmd *cobra.Command, args []string) error {
		if bucket == "" || key == "" {
			return fmt.Errorf("--bucket and --key flags are required")
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		ctx := context.Background()
		meta, err := client.Stat(ctx, bucket, key)
		if err != nil {
			return fmt.Errorf("failed to stat object: %w", err)
		}

		fmt.Printf("Object: %s/%s\n", bucket, key)
		fmt.Printf("Size: %d bytes\n", meta.Size)
		fmt.Printf("ETag: %s\n", meta.ETag)
		fmt.Printf("Content-Type: %s\n", meta.ContentType)
		fmt.Printf("Last Modified: %s\n", meta.LastModified.Format("2006-01-02 15:04:05"))

		if len(meta.Custom) > 0 {
			fmt.Printf("Custom Metadata:\n")
			for k, v := range meta.Custom {
				fmt.Printf("  %s: %v\n", k, v)
			}
		}

		return nil
	},
}

var listCmd = &cobra.Command{
	Use:   "list [--prefix <prefix>]",
	Short: "List objects in a bucket",
	Long:  "List all objects in a bucket, optionally filtered by prefix",
	RunE: func(cmd *cobra.Command, args []string) error {
		if bucket == "" {
			return fmt.Errorf("--bucket flag is required")
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		prefix, _ := cmd.Flags().GetString("prefix")

		ctx := context.Background()
		opts := &omnistore.ListOptions{}
		if prefix != "" {
			opts.Prefix = prefix
		}

		page, err := client.List(ctx, bucket, opts)
		if err != nil {
			return fmt.Errorf("failed to list objects: %w", err)
		}

		if len(page.Objects) == 0 {
			fmt.Printf("No objects found in bucket '%s'\n", bucket)
			if prefix != "" {
				fmt.Printf("(with prefix '%s')\n", prefix)
			}
			return nil
		}

		fmt.Printf("Objects in bucket '%s'", bucket)
		if prefix != "" {
			fmt.Printf(" (prefix: '%s')", prefix)
		}
		fmt.Printf(":\n\n")

		for _, obj := range page.Objects {
			objKey := obj.Custom["key"]
			if objKey == nil {
				objKey = "unknown"
			}
			fmt.Printf("%-40s %10d bytes  %s\n",
				objKey,
				obj.Size,
				obj.LastModified.Format("2006-01-02 15:04:05"))
		}

		fmt.Printf("\nTotal: %d objects\n", len(page.Objects))
		if page.NextCursor != "" {
			fmt.Printf("(More results available - use pagination to see all)\n")
		}

		return nil
	},
}

var deleteCmd = &cobra.Command{
	Use:   "delete --key <key>",
	Short: "Delete an object",
	Long:  "Delete an object from the store",
	RunE: func(cmd *cobra.Command, args []string) error {
		if bucket == "" || key == "" {
			return fmt.Errorf("--bucket and --key flags are required")
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		ctx := context.Background()
		err = client.Delete(ctx, bucket, key)
		if err != nil {
			return fmt.Errorf("failed to delete object: %w", err)
		}

		fmt.Printf("✓ Deleted %s/%s\n", bucket, key)
		return nil
	},
}

var presignCmd = &cobra.Command{
	Use:   "presign --key <key> [--method <method>] [--expires <duration>]",
	Short: "Generate a pre-signed URL",
	Long:  "Generate a pre-signed URL for temporary access to an object",
	RunE: func(cmd *cobra.Command, args []string) error {
		if bucket == "" || key == "" {
			return fmt.Errorf("--bucket and --key flags are required")
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		// Check if client supports presigning
		caps := client.Caps()
		if !caps.Presign {
			return fmt.Errorf("this storage backend does not support pre-signed URLs")
		}

		method, _ := cmd.Flags().GetString("method")
		if method == "" {
			method = "GET"
		}

		expires, _ := cmd.Flags().GetString("expires")

		opts := &omnistore.PresignOptions{
			Method: method,
		}

		if expires != "" {
			duration, err := time.ParseDuration(expires)
			if err != nil {
				return fmt.Errorf("invalid duration format: %s", expires)
			}
			opts.Expiry = duration
		}

		ctx := context.Background()
		var url string
		var presignErr error

		if strings.ToUpper(method) == "GET" {
			presignURL, err := client.PresignGet(ctx, bucket, key, opts)
			if err != nil {
				presignErr = err
			} else {
				url = presignURL.String()
			}
		} else if strings.ToUpper(method) == "PUT" {
			presignURL, err := client.PresignPut(ctx, bucket, key, opts)
			if err != nil {
				presignErr = err
			} else {
				url = presignURL.String()
			}
		} else {
			return fmt.Errorf("unsupported method: %s (use GET or PUT)", method)
		}

		if presignErr != nil {
			return fmt.Errorf("failed to generate pre-signed URL: %w", presignErr)
		}

		fmt.Printf("Pre-signed URL (%s):\n%s\n", method, url)
		return nil
	},
}

func init() {
	// Command-specific flags
	putCmd.Flags().StringVar(&key, "key", "", "Object key")
	putCmd.Flags().StringVar(&file, "file", "", "Local file to upload")

	getCmd.Flags().StringVar(&key, "key", "", "Object key")
	getCmd.Flags().StringVar(&file, "file", "", "Output file (stdout if not specified)")

	statCmd.Flags().StringVar(&key, "key", "", "Object key")

	listCmd.Flags().String("prefix", "", "Filter objects by prefix")

	deleteCmd.Flags().StringVar(&key, "key", "", "Object key")

	presignCmd.Flags().StringVar(&key, "key", "", "Object key")
	presignCmd.Flags().String("method", "GET", "HTTP method (GET or PUT)")
	presignCmd.Flags().String("expires", "15m", "Expiration time (e.g., 15m, 1h)")
}

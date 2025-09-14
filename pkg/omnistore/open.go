package omnistore

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// OpenFromDSN creates a new Client by parsing the provided DSN and dispatching
// to the appropriate registered driver with converted configuration.
//
// The DSN is parsed using ParseDSN, and the resulting key-value map is converted
// into the appropriate driver configuration struct based on the scheme.
//
// Example DSNs:
//   - file:///path/to/storage
//   - s3://access_key:secret_key@us-east-1?bucket=mybucket&endpoint=http://localhost:9000
//
// Returns an error if the DSN is invalid, the driver is not registered,
// or the driver fails to initialize.
func OpenFromDSN(ctx context.Context, dsn string) (Client, error) {
	scheme, cfg, err := ParseDSN(dsn)
	if err != nil {
		return nil, &Error{
			Op:  "OpenFromDSN",
			Err: fmt.Errorf("failed to parse DSN: %w", err),
		}
	}

	// Convert the key-value map to driver-specific config
	driverConfig, err := convertToDriverConfig(scheme, cfg)
	if err != nil {
		return nil, &Error{
			Op:  "OpenFromDSN",
			Err: fmt.Errorf("failed to convert config for scheme %q: %w", scheme, err),
		}
	}

	// Open the client using the registry
	client, err := Open(ctx, scheme, driverConfig)
	if err != nil {
		return nil, &Error{
			Op:  "OpenFromDSN",
			Err: fmt.Errorf("failed to open client: %w", err),
		}
	}

	return client, nil
}

// convertToDriverConfig converts a key-value configuration map to the
// appropriate driver configuration struct based on the scheme.
func convertToDriverConfig(scheme string, cfg map[string]string) (interface{}, error) {
	switch scheme {
	case "file":
		return convertToFilesystemConfig(cfg)
	case "s3":
		return convertToS3Config(cfg)
	case "gdrive":
		return convertToGDriveConfig(cfg)
	default:
		// For unknown schemes, return the raw config map
		// This allows for custom drivers that accept map[string]string
		return cfg, nil
	}
}

// convertToFilesystemConfig converts a config map to filesystem driver config.
func convertToFilesystemConfig(cfg map[string]string) (interface{}, error) {
	// For filesystem driver, we can return the map[string]string directly
	// The driver will extract the 'path' key and use it as BasePath
	return cfg, nil
}

// convertToS3Config converts a config map to S3 driver config.
func convertToS3Config(cfg map[string]string) (interface{}, error) {
	config := map[string]interface{}{
		"Common": convertToCommonConfig(cfg),
	}

	// Map S3-specific configuration
	if region, ok := cfg["region"]; ok {
		config["Region"] = region
	} else {
		config["Region"] = "us-east-1" // Default region
	}

	if bucket, ok := cfg["bucket"]; ok {
		config["Bucket"] = bucket
	} else if path, ok := cfg["path"]; ok {
		// Extract bucket from path if provided as path component
		parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
		if len(parts) > 0 && parts[0] != "" {
			config["Bucket"] = parts[0]
		}
	}

	if accessKey, ok := cfg["access_key"]; ok {
		config["AccessKeyID"] = accessKey
	}
	if secretKey, ok := cfg["secret_key"]; ok {
		config["SecretAccessKey"] = secretKey
	}
	if token, ok := cfg["session_token"]; ok {
		config["SessionToken"] = token
	}
	if endpoint, ok := cfg["endpoint"]; ok {
		config["Endpoint"] = endpoint
	}

	// Handle boolean configurations
	if forcePathStyle, ok := cfg["force_path_style"]; ok {
		if val, err := strconv.ParseBool(forcePathStyle); err == nil {
			config["ForcePathStyle"] = val
		}
	}
	if tlsInsecure, ok := cfg["tls_insecure_skip_verify"]; ok {
		if val, err := strconv.ParseBool(tlsInsecure); err == nil {
			config["TLSInsecureSkipVerify"] = val
		}
	}

	return config, nil
}

// convertToCommonConfig converts configuration keys to CommonConfig.
func convertToCommonConfig(cfg map[string]string) CommonConfig {
	common := CommonConfig{
		Logger: NopLogger{},
	}

	if userAgent, ok := cfg["user_agent"]; ok {
		common.UserAgent = userAgent
	}

	if retryMaxStr, ok := cfg["retry_max"]; ok {
		if val, err := strconv.Atoi(retryMaxStr); err == nil {
			common.RetryMax = val
		}
	}

	if retryBackoffMinStr, ok := cfg["retry_backoff_min"]; ok {
		if val, err := time.ParseDuration(retryBackoffMinStr); err == nil {
			common.RetryBackoffMin = val
		}
	}

	if retryBackoffMaxStr, ok := cfg["retry_backoff_max"]; ok {
		if val, err := time.ParseDuration(retryBackoffMaxStr); err == nil {
			common.RetryBackoffMax = val
		}
	}

	return common
}

// convertToGDriveConfig converts a config map to Google Drive driver config.
func convertToGDriveConfig(cfg map[string]string) (interface{}, error) {
	// For Google Drive driver, we can return the map[string]string directly
	// The driver will extract the required keys (folder_id, access_token, etc.)
	return cfg, nil
}

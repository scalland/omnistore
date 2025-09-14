package omnistore

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// CommonConfig contains common configuration options shared across drivers.
type CommonConfig struct {
	// UserAgent is the user agent string to include in requests.
	UserAgent string

	// RetryMax is the maximum number of retry attempts for failed operations.
	RetryMax int

	// RetryBackoffMin is the minimum backoff duration between retry attempts.
	RetryBackoffMin time.Duration

	// RetryBackoffMax is the maximum backoff duration between retry attempts.
	RetryBackoffMax time.Duration

	// Logger is the logger instance to use for logging operations.
	Logger Logger
}

// Logger defines the interface for logging operations.
type Logger interface {
	// Debugf logs a debug message with formatting.
	Debugf(format string, args ...interface{})

	// Infof logs an info message with formatting.
	Infof(format string, args ...interface{})

	// Warnf logs a warning message with formatting.
	Warnf(format string, args ...interface{})

	// Errorf logs an error message with formatting.
	Errorf(format string, args ...interface{})
}

// NopLogger is a no-op logger that discards all log messages.
type NopLogger struct{}

// Debugf implements the Logger interface with no-op behavior.
func (NopLogger) Debugf(format string, args ...interface{}) {}

// Infof implements the Logger interface with no-op behavior.
func (NopLogger) Infof(format string, args ...interface{}) {}

// Warnf implements the Logger interface with no-op behavior.
func (NopLogger) Warnf(format string, args ...interface{}) {}

// Errorf implements the Logger interface with no-op behavior.
func (NopLogger) Errorf(format string, args ...interface{}) {}

// ParseDSN parses a Data Source Name (DSN) string and returns the scheme
// and a key-value map of configuration parameters.
//
// Supported formats:
//   - s3://access:secret@us-east-1?bucket=myb&endpoint=https://s3.example.com
//   - file:///base/path
//   - gdrive://token=<token>?folder_id=<id>
//   - scheme://[userinfo@]host[:port][/path][?query]
//
// The function extracts:
//   - scheme: The protocol/driver scheme (e.g., "s3", "file", "gdrive")
//   - cfg: A map containing all configuration parameters including:
//   - userinfo components (username, password) if present
//   - host, port, path components if present
//   - all query parameters
func ParseDSN(dsn string) (scheme string, cfg map[string]string, err error) {
	if dsn == "" {
		return "", nil, &Error{
			Op:  "ParseDSN",
			Err: fmt.Errorf("DSN cannot be empty"),
		}
	}

	// Parse the DSN as a URL
	u, err := url.Parse(dsn)
	if err != nil {
		return "", nil, &Error{
			Op:  "ParseDSN",
			Err: fmt.Errorf("invalid DSN format: %w", err),
		}
	}

	if u.Scheme == "" {
		return "", nil, &Error{
			Op:  "ParseDSN",
			Err: fmt.Errorf("DSN must include a scheme"),
		}
	}

	cfg = make(map[string]string)

	// Extract userinfo (username:password)
	if u.User != nil {
		if username := u.User.Username(); username != "" {
			if containsControlChars(username) {
				return "", nil, &Error{
					Op:  "ParseDSN",
					Err: fmt.Errorf("DSN username contains invalid characters"),
				}
			}
			cfg["username"] = username
		}
		if password, hasPassword := u.User.Password(); hasPassword {
			if containsControlChars(password) {
				return "", nil, &Error{
					Op:  "ParseDSN",
					Err: fmt.Errorf("DSN password contains invalid characters"),
				}
			}
			cfg["password"] = password
		}
	}

	// Extract host
	if u.Host != "" {
		if containsControlChars(u.Host) {
			return "", nil, &Error{
				Op:  "ParseDSN",
				Err: fmt.Errorf("DSN host contains invalid characters"),
			}
		}
		cfg["host"] = u.Host

		// For schemes like s3://, the host might represent a region
		// For file://, there's typically no host
		if u.Hostname() != "" {
			cfg["hostname"] = u.Hostname()
		}
		if u.Port() != "" {
			cfg["port"] = u.Port()
		}
	}

	// Extract path
	if u.Path != "" {
		if containsControlChars(u.Path) {
			return "", nil, &Error{
				Op:  "ParseDSN",
				Err: fmt.Errorf("DSN path contains invalid characters"),
			}
		}
		cfg["path"] = u.Path

		// For file:// URLs, path is the full filesystem path
		// For other schemes, we might want to clean it up
		if u.Scheme == "file" {
			// For file URLs, preserve the full path
			cfg["path"] = u.Path
		} else {
			// For other schemes, remove leading slash if present
			path := strings.TrimPrefix(u.Path, "/")
			if path != "" {
				cfg["path"] = path
			}
		}
	}

	// Extract query parameters
	for key, values := range u.Query() {
		if len(values) > 0 {
			value := values[0]

			// Validate key and value don't contain null bytes or other control characters
			if containsControlChars(key) {
				return "", nil, &Error{
					Op:  "ParseDSN",
					Err: fmt.Errorf("DSN query parameter key contains invalid characters"),
				}
			}
			if containsControlChars(value) {
				return "", nil, &Error{
					Op:  "ParseDSN",
					Err: fmt.Errorf("DSN query parameter value contains invalid characters"),
				}
			}

			// Take the first value if multiple values are provided
			cfg[key] = value
		}
	}

	// Handle special cases for different schemes
	switch u.Scheme {
	case "s3":
		// For S3, the host is typically the region
		if u.Host != "" {
			cfg["region"] = u.Host
		}
		// Map common S3 userinfo to access credentials
		if username := cfg["username"]; username != "" {
			cfg["access_key"] = username
			delete(cfg, "username")
		}
		if password := cfg["password"]; password != "" {
			cfg["secret_key"] = password
			delete(cfg, "password")
		}
	case "file":
		// For file URLs, ensure we have the full path
		if u.Path == "" {
			return "", nil, &Error{
				Op:  "ParseDSN",
				Err: fmt.Errorf("file:// DSN must include a path"),
			}
		}
	case "gdrive":
		// For Google Drive, we expect token in the authority or query
		// Handle token in authority: gdrive://token=abc?folder_id=123
		if u.Host != "" && strings.HasPrefix(u.Host, "token=") {
			cfg["token"] = strings.TrimPrefix(u.Host, "token=")
		}
	}

	return u.Scheme, cfg, nil
}

// containsControlChars checks if a string contains null bytes or other control characters
func containsControlChars(s string) bool {
	for _, r := range s {
		if r <= 0x1F || r == 0x7F {
			return true
		}
	}
	return false
}

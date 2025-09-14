package omnistore

import (
	"reflect"
	"testing"
	"time"
)

func TestCommonConfig(t *testing.T) {
	logger := &NopLogger{}
	config := CommonConfig{
		UserAgent:       "test-agent/1.0",
		RetryMax:        3,
		RetryBackoffMin: time.Second,
		RetryBackoffMax: time.Minute,
		Logger:          logger,
	}

	if config.UserAgent != "test-agent/1.0" {
		t.Errorf("UserAgent = %q, want %q", config.UserAgent, "test-agent/1.0")
	}
	if config.RetryMax != 3 {
		t.Errorf("RetryMax = %d, want %d", config.RetryMax, 3)
	}
	if config.RetryBackoffMin != time.Second {
		t.Errorf("RetryBackoffMin = %v, want %v", config.RetryBackoffMin, time.Second)
	}
	if config.RetryBackoffMax != time.Minute {
		t.Errorf("RetryBackoffMax = %v, want %v", config.RetryBackoffMax, time.Minute)
	}
	if config.Logger != logger {
		t.Errorf("Logger mismatch")
	}
}

func TestNopLogger(t *testing.T) {
	logger := &NopLogger{}

	// These should not panic or cause any issues
	logger.Debugf("debug message: %s", "test")
	logger.Infof("info message: %d", 42)
	logger.Warnf("warn message: %v", true)
	logger.Errorf("error message: %v", ErrNotFound)

	// Test that NopLogger implements Logger interface
	var _ Logger = (*NopLogger)(nil)
}

func TestParseDSN(t *testing.T) {
	tests := []struct {
		name           string
		dsn            string
		expectedScheme string
		expectedCfg    map[string]string
		expectError    bool
	}{
		{
			name:           "S3 with credentials and query params",
			dsn:            "s3://access:secret@us-east-1?bucket=myb&endpoint=https://s3.example.com",
			expectedScheme: "s3",
			expectedCfg: map[string]string{
				"access_key": "access",
				"secret_key": "secret",
				"region":     "us-east-1",
				"hostname":   "us-east-1",
				"host":       "us-east-1",
				"bucket":     "myb",
				"endpoint":   "https://s3.example.com",
			},
		},
		{
			name:           "S3 minimal",
			dsn:            "s3://us-west-2",
			expectedScheme: "s3",
			expectedCfg: map[string]string{
				"region":   "us-west-2",
				"hostname": "us-west-2",
				"host":     "us-west-2",
			},
		},
		{
			name:           "file with absolute path",
			dsn:            "file:///base/path",
			expectedScheme: "file",
			expectedCfg: map[string]string{
				"path": "/base/path",
			},
		},
		{
			name:           "file with relative path",
			dsn:            "file://./data",
			expectedScheme: "file",
			expectedCfg: map[string]string{
				"host":     ".",
				"hostname": ".",
				"path":     "/data",
			},
		},
		{
			name:           "Google Drive with token",
			dsn:            "gdrive://token=abc123?folder_id=xyz789",
			expectedScheme: "gdrive",
			expectedCfg: map[string]string{
				"token":     "abc123",
				"host":      "token=abc123",
				"hostname":  "token=abc123",
				"folder_id": "xyz789",
			},
		},
		{
			name:           "Azure with connection string params",
			dsn:            "azure://account.blob.core.windows.net/container?key=secretkey&sas=token",
			expectedScheme: "azure",
			expectedCfg: map[string]string{
				"host":     "account.blob.core.windows.net",
				"hostname": "account.blob.core.windows.net",
				"path":     "container",
				"key":      "secretkey",
				"sas":      "token",
			},
		},
		{
			name:           "GCS with service account",
			dsn:            "gcs://project-id/bucket?credentials=/path/to/creds.json",
			expectedScheme: "gcs",
			expectedCfg: map[string]string{
				"host":        "project-id",
				"hostname":    "project-id",
				"path":        "bucket",
				"credentials": "/path/to/creds.json",
			},
		},
		{
			name:           "Complex URL with port and path",
			dsn:            "minio://access:secret@localhost:9000/bucket/prefix?ssl=false&region=us-east-1",
			expectedScheme: "minio",
			expectedCfg: map[string]string{
				"username": "access",
				"password": "secret",
				"host":     "localhost:9000",
				"hostname": "localhost",
				"port":     "9000",
				"path":     "bucket/prefix",
				"ssl":      "false",
				"region":   "us-east-1",
			},
		},
		{
			name:           "URL with encoded characters",
			dsn:            "s3://user%40example.com:pass%2Bword@region?bucket=my%2Dbucket",
			expectedScheme: "s3",
			expectedCfg: map[string]string{
				"access_key": "user@example.com",
				"secret_key": "pass+word",
				"region":     "region",
				"host":       "region",
				"hostname":   "region",
				"bucket":     "my-bucket",
			},
		},
		{
			name:           "Query with multiple values (takes first)",
			dsn:            "test://host?param=value1&param=value2&other=single",
			expectedScheme: "test",
			expectedCfg: map[string]string{
				"host":     "host",
				"hostname": "host",
				"param":    "value1", // Should take the first value
				"other":    "single",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme, cfg, err := ParseDSN(tt.dsn)

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if scheme != tt.expectedScheme {
				t.Errorf("Scheme = %q, want %q", scheme, tt.expectedScheme)
			}

			if !reflect.DeepEqual(cfg, tt.expectedCfg) {
				t.Errorf("Config mismatch.\nGot: %+v\nWant: %+v", cfg, tt.expectedCfg)
			}
		})
	}
}

func TestParseDSN_ErrorCases(t *testing.T) {
	errorTests := []struct {
		name        string
		dsn         string
		expectError bool
	}{
		{
			name:        "empty DSN",
			dsn:         "",
			expectError: true,
		},
		{
			name:        "no scheme",
			dsn:         "//host/path",
			expectError: true,
		},
		{
			name:        "invalid URL format",
			dsn:         "ht!tp://invalid-url",
			expectError: true,
		},
		{
			name:        "file without path",
			dsn:         "file://",
			expectError: true,
		},
		{
			name:        "scheme only",
			dsn:         "s3://",
			expectError: false, // This should be valid, just empty config
		},
	}

	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := ParseDSN(tt.dsn)

			if tt.expectError && err == nil {
				t.Errorf("Expected error but got none")
			}

			if !tt.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}

			// If we expect an error, verify it's an omnistore Error
			if tt.expectError && err != nil {
				omnistoreErr := AsErr(err)
				if omnistoreErr == nil {
					t.Errorf("Expected omnistore Error, got %T", err)
				}
				if omnistoreErr != nil && omnistoreErr.Op != "ParseDSN" {
					t.Errorf("Expected Op=ParseDSN, got %q", omnistoreErr.Op)
				}
			}
		})
	}
}

func TestParseDSN_SpecialCases(t *testing.T) {
	t.Run("S3 credential mapping", func(t *testing.T) {
		scheme, cfg, err := ParseDSN("s3://myaccess:mysecret@region")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if scheme != "s3" {
			t.Errorf("Scheme = %q, want s3", scheme)
		}

		// Should map username/password to access_key/secret_key for S3
		if cfg["access_key"] != "myaccess" {
			t.Errorf("access_key = %q, want myaccess", cfg["access_key"])
		}
		if cfg["secret_key"] != "mysecret" {
			t.Errorf("secret_key = %q, want mysecret", cfg["secret_key"])
		}

		// Should not have username/password
		if _, exists := cfg["username"]; exists {
			t.Errorf("username should not exist in S3 config")
		}
		if _, exists := cfg["password"]; exists {
			t.Errorf("password should not exist in S3 config")
		}
	})

	t.Run("non-S3 credential preservation", func(t *testing.T) {
		scheme, cfg, err := ParseDSN("minio://myuser:mypass@host")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if scheme != "minio" {
			t.Errorf("Scheme = %q, want minio", scheme)
		}

		// Should preserve username/password for non-S3 schemes
		if cfg["username"] != "myuser" {
			t.Errorf("username = %q, want myuser", cfg["username"])
		}
		if cfg["password"] != "mypass" {
			t.Errorf("password = %q, want mypass", cfg["password"])
		}
	})

	t.Run("file path preservation", func(t *testing.T) {
		scheme, cfg, err := ParseDSN("file:///absolute/path/to/data")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if scheme != "file" {
			t.Errorf("Scheme = %q, want file", scheme)
		}

		// File paths should be preserved exactly
		if cfg["path"] != "/absolute/path/to/data" {
			t.Errorf("path = %q, want /absolute/path/to/data", cfg["path"])
		}
	})
}

func TestParseDSN_EdgeCases(t *testing.T) {
	t.Run("empty query values", func(t *testing.T) {
		scheme, cfg, err := ParseDSN("test://host?empty=&nonempty=value")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if scheme != "test" {
			t.Errorf("Scheme = %q, want test", scheme)
		}

		// Empty query parameter should still be included
		if cfg["empty"] != "" {
			t.Errorf("empty = %q, want empty string", cfg["empty"])
		}
		if cfg["nonempty"] != "value" {
			t.Errorf("nonempty = %q, want value", cfg["nonempty"])
		}
	})

	t.Run("special characters in values", func(t *testing.T) {
		// Test URL encoding/decoding
		scheme, cfg, err := ParseDSN("test://user%40domain:p%40ss%2Bw0rd@host?param=value%20with%20spaces")
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if scheme != "test" {
			t.Errorf("Scheme = %q, want test", scheme)
		}

		if cfg["username"] != "user@domain" {
			t.Errorf("username = %q, want user@domain", cfg["username"])
		}
		if cfg["password"] != "p@ss+w0rd" {
			t.Errorf("password = %q, want p@ss+w0rd", cfg["password"])
		}
		if cfg["param"] != "value with spaces" {
			t.Errorf("param = %q, want 'value with spaces'", cfg["param"])
		}
	})
}

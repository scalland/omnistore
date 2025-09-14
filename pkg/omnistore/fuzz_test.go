package omnistore

import (
	"strings"
	"testing"
)

// FuzzCleanKey tests the CleanKey function with random inputs to ensure
// it never panics and maintains security invariants.
func FuzzCleanKey(f *testing.F) {
	// Seed with known test cases
	testCases := []string{
		"",
		"normal-key",
		"path/to/file",
		"/absolute/path",
		"//double//slash",
		"../traversal",
		"./current",
		"key with spaces",
		"key\x00with\x1fnull",
		"key\twith\ttabs",
		"key\nwith\nnewlines",
		"..not-traversal",
		"key..",
		"...",
		"key/../other",
		"/",
		"//",
		"///",
		"key/",
		"/key/",
		"key//other",
		"a/./b",
		"a/../b",
		"key with unicode: αβγ",
		strings.Repeat("long", 100),
		strings.Repeat("/", 100),
	}

	for _, tc := range testCases {
		f.Add(tc)
	}

	f.Fuzz(func(t *testing.T, input string) {
		// CleanKey must never panic
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("CleanKey panicked with input %q: %v", input, r)
			}
		}()

		result, err := CleanKey(input)

		if err == nil {
			// If no error, validate the result maintains security invariants

			// Must not be empty if succeeded
			if result == "" {
				t.Errorf("CleanKey returned empty result without error for input %q", input)
			}

			// Must not contain control characters
			for i, r := range result {
				if r <= 0x1F || r == 0x7F {
					t.Errorf("CleanKey result contains control character at position %d (0x%02X) for input %q -> %q",
						i, r, input, result)
				}
			}

			// Must not contain path traversal components
			parts := strings.Split(result, "/")
			for _, part := range parts {
				if part == ".." {
					t.Errorf("CleanKey result contains path traversal component for input %q -> %q",
						input, result)
				}
				if part == "." {
					t.Errorf("CleanKey result contains current directory reference for input %q -> %q",
						input, result)
				}
			}

			// Must not start with slash (absolute path)
			if strings.HasPrefix(result, "/") {
				t.Errorf("CleanKey result starts with slash for input %q -> %q", input, result)
			}

			// Must not contain consecutive slashes
			if strings.Contains(result, "//") {
				t.Errorf("CleanKey result contains consecutive slashes for input %q -> %q", input, result)
			}

			// Must not end with slash (unless it's a single character key that somehow becomes "/")
			if len(result) > 1 && strings.HasSuffix(result, "/") {
				t.Errorf("CleanKey result ends with slash for input %q -> %q", input, result)
			}

			// Must not start or end with space
			if strings.HasPrefix(result, " ") || strings.HasSuffix(result, " ") {
				t.Errorf("CleanKey result has leading/trailing spaces for input %q -> %q", input, result)
			}
		}

		// Round-trip test: if we can clean a key, cleaning it again should yield the same result
		if err == nil {
			result2, err2 := CleanKey(result)
			if err2 != nil {
				t.Errorf("CleanKey round-trip failed: first clean succeeded but second failed for input %q -> %q: %v",
					input, result, err2)
			} else if result != result2 {
				t.Errorf("CleanKey is not idempotent: %q -> %q -> %q", input, result, result2)
			}
		}
	})
}

// FuzzParseDSN tests the ParseDSN function with random inputs to ensure
// it never panics and maintains parsing invariants.
func FuzzParseDSN(f *testing.F) {
	// Seed with known test cases
	testCases := []string{
		"",
		"file:///tmp",
		"s3://access:secret@us-east-1",
		"s3://access:secret@us-east-1?bucket=mybucket",
		"s3://access:secret@us-east-1/bucket",
		"gdrive://token=abc123?folder_id=xyz",
		"onedrive://token=def456&drive_id=123",
		"dropbox://token=ghi789",
		"invalid",
		"://empty-scheme",
		"scheme:",
		"scheme://",
		"scheme://host",
		"scheme://host:port",
		"scheme://user@host",
		"scheme://user:pass@host",
		"scheme://user:pass@host:port/path?query=value&other=val#fragment",
		"file://",
		"file:///",
		"file:///path/with spaces",
		"s3://key:secret@region?param=value&other=123",
		"scheme://host?key=value&key=duplicate",
		"scheme://host?malformed=",
		"scheme://host?=emptykey",
		"scheme://host?key=value&",
		"scheme://user%40domain.com:pass@host",
		"http://example.com:8080/path?query=value#fragment",
		"ftp://user:password@ftp.example.com:21/directory/",
		"ldap://[2001:db8::1]:389/c=US??sub?(cn=John%20Doe)",
		strings.Repeat("a", 1000) + "://host",
		"scheme://" + strings.Repeat("host", 100),
	}

	for _, tc := range testCases {
		f.Add(tc)
	}

	f.Fuzz(func(t *testing.T, input string) {
		// ParseDSN must never panic
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("ParseDSN panicked with input %q: %v", input, r)
			}
		}()

		scheme, cfg, err := ParseDSN(input)

		if err == nil {
			// If no error, validate the result maintains parsing invariants

			// Scheme must not be empty if parsing succeeded
			if scheme == "" {
				t.Errorf("ParseDSN returned empty scheme without error for input %q", input)
			}

			// Config map must not be nil
			if cfg == nil {
				t.Errorf("ParseDSN returned nil config without error for input %q", input)
			}

			// Scheme should be lowercase and not contain invalid characters
			if scheme != strings.ToLower(scheme) {
				t.Errorf("ParseDSN returned non-lowercase scheme %q for input %q", scheme, input)
			}

			// Config values should not contain null bytes or other problematic characters
			for key, value := range cfg {
				if strings.Contains(key, "\x00") {
					t.Errorf("ParseDSN config key contains null byte: %q for input %q", key, input)
				}
				if strings.Contains(value, "\x00") {
					t.Errorf("ParseDSN config value contains null byte: %q for input %q", value, input)
				}
			}
		}

		// Test round-trip property for valid DSNs
		if err == nil && scheme != "" && cfg != nil {
			// We can't perfectly round-trip arbitrary DSNs since we may normalize them,
			// but we can verify that parsing the same input twice gives the same result
			scheme2, cfg2, err2 := ParseDSN(input)
			if err2 != nil {
				t.Errorf("ParseDSN round-trip failed: first parse succeeded but second failed for input %q: %v",
					input, err2)
			} else {
				if scheme != scheme2 {
					t.Errorf("ParseDSN scheme inconsistent: %q vs %q for input %q", scheme, scheme2, input)
				}

				// Compare config maps
				if len(cfg) != len(cfg2) {
					t.Errorf("ParseDSN config length inconsistent: %d vs %d for input %q",
						len(cfg), len(cfg2), input)
				} else {
					for key, value := range cfg {
						if value2, ok := cfg2[key]; !ok || value != value2 {
							t.Errorf("ParseDSN config inconsistent: cfg[%q]=%q vs cfg2[%q]=%q for input %q",
								key, value, key, value2, input)
						}
					}
				}
			}
		}
	})
}

// FuzzValidateKey tests the ValidateKey function which should behave exactly
// like CleanKey but only return the error.
func FuzzValidateKey(f *testing.F) {
	testCases := []string{
		"normal-key", "path/to/file", "../traversal", "\x00control",
		"", "   ", "/absolute", "//double",
	}

	for _, tc := range testCases {
		f.Add(tc)
	}

	f.Fuzz(func(t *testing.T, input string) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("ValidateKey panicked with input %q: %v", input, r)
			}
		}()

		// ValidateKey should give same error as CleanKey
		_, cleanErr := CleanKey(input)
		validateErr := ValidateKey(input)

		if (cleanErr == nil) != (validateErr == nil) {
			t.Errorf("ValidateKey/CleanKey error mismatch for input %q: clean_err=%v, validate_err=%v",
				input, cleanErr, validateErr)
		}
	})
}

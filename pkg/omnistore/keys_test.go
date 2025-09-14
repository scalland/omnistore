package omnistore

import (
	"strings"
	"testing"
)

func TestCleanKey_ValidKeys(t *testing.T) {
	validKeys := map[string]string{
		// Basic valid keys
		"simple.txt":           "simple.txt",
		"path/to/file.txt":     "path/to/file.txt",
		"deep/nested/path.txt": "deep/nested/path.txt",

		// Keys that need cleaning
		"//double//slash.txt":     "double/slash.txt",     // Collapse double slashes
		"/leading/slash.txt":      "leading/slash.txt",    // Remove leading slash
		"///multiple/leading.txt": "multiple/leading.txt", // Remove multiple leading slashes
		"trailing/slash/":         "trailing/slash",       // Remove trailing slash (via path.Clean)

		// Space trimming (only spaces, not other whitespace)
		"  spaced.txt  ": "spaced.txt", // Trim spaces

		// Special characters (allowed)
		"file-with-dashes.txt":         "file-with-dashes.txt",
		"file_with_underscores.txt":    "file_with_underscores.txt",
		"file.with.dots.txt":           "file.with.dots.txt",
		"file (with parens).txt":       "file (with parens).txt",
		"file[with]brackets.txt":       "file[with]brackets.txt",
		"file{with}braces.txt":         "file{with}braces.txt",
		"file+with+plus.txt":           "file+with+plus.txt",
		"file=with=equals.txt":         "file=with=equals.txt",
		"file@with@at.txt":             "file@with@at.txt",
		"file#with#hash.txt":           "file#with#hash.txt",
		"file&with&ampersand.txt":      "file&with&ampersand.txt",
		"file%20with%20encoded.txt":    "file%20with%20encoded.txt",
		"file with spaces.txt":         "file with spaces.txt",
		"file,with,commas.txt":         "file,with,commas.txt",
		"file;with;semicolons.txt":     "file;with;semicolons.txt",
		"file:with:colons.txt":         "file:with:colons.txt",
		"file?with?questions.txt":      "file?with?questions.txt",
		"file'with'quotes.txt":         "file'with'quotes.txt",
		"file\"with\"doublequotes.txt": "file\"with\"doublequotes.txt",

		// Unicode characters
		"файл.txt":    "файл.txt",    // Cyrillic
		"文件.txt":      "文件.txt",      // Chinese
		"ファイル.txt":    "ファイル.txt",    // Japanese
		"파일.txt":      "파일.txt",      // Korean
		"archivo.txt": "archivo.txt", // Spanish with accent
		"fichier.txt": "fichier.txt", // French
		"datei.txt":   "datei.txt",   // German
		"αρχείο.txt":  "αρχείο.txt",  // Greek
		"emoji-😀.txt": "emoji-😀.txt", // Emoji
	}

	for input, expected := range validKeys {
		t.Run(input, func(t *testing.T) {
			result, err := CleanKey(input)
			if err != nil {
				t.Fatalf("Expected no error for %q, got %v", input, err)
			}
			if result != expected {
				t.Errorf("Expected %q, got %q", expected, result)
			}
		})
	}
}

func TestCleanKey_InvalidKeys(t *testing.T) {
	invalidKeys := []struct {
		key    string
		reason string
	}{
		// Empty keys
		{"", "empty key"},
		{"   ", "spaces only"},
		{"\t", "tab character (control)"},
		{"\n", "newline character (control)"},
		{"\t\n", "tab and newline characters (control)"},

		// Path traversal
		{"../file.txt", "parent directory traversal"},
		{"dir/../file.txt", "parent directory traversal"},
		{"../../../etc/passwd", "multiple parent directory traversal"},
		{"dir/../../file.txt", "parent directory traversal"},
		{"./file.txt", "current directory"}, // path.Clean converts this to just "file.txt", but our validation catches "."

		// Control characters (0x00-0x1F and 0x7F)
		{"file\x00.txt", "null character"},
		{"file\x01.txt", "control character 0x01"},
		{"file\x02.txt", "control character 0x02"},
		{"file\x08.txt", "control character 0x08 (backspace)"},
		{"file\x09.txt", "control character 0x09 (tab)"},     // This should fail
		{"file\x0A.txt", "control character 0x0A (newline)"}, // This should fail
		{"file\x0D.txt", "control character 0x0D (carriage return)"},
		{"file\x1B.txt", "control character 0x1B (escape)"},
		{"file\x1F.txt", "control character 0x1F"},
		{"file\x7F.txt", "control character 0x7F (delete)"},

		// Only slashes
		{"/", "only slash"},
		{"//", "only slashes"},
		{"///", "only slashes"},

		// Keys that contain current directory references
		{".", "current directory"},
		{"./", "current directory"},
		{"./.", "current directory"},
		{"./file.txt", "current directory reference"},
	}

	for _, tc := range invalidKeys {
		t.Run(tc.key+"_"+tc.reason, func(t *testing.T) {
			result, err := CleanKey(tc.key)
			if err == nil {
				t.Fatalf("Expected error for %q (%s), but got result %q", tc.key, tc.reason, result)
			}

			// Verify it's wrapped as an omnistore.Error
			var omnistoreErr *Error
			if !AsErr(err).IsOmnistoreError() {
				t.Errorf("Expected omnistore.Error, got %T: %v", err, err)
			} else {
				omnistoreErr = AsErr(err)
				if omnistoreErr.Op != "CleanKey" {
					t.Errorf("Expected Op to be 'CleanKey', got %s", omnistoreErr.Op)
				}
			}
		})
	}
}

func TestCleanKey_EdgeCases(t *testing.T) {
	edgeCases := map[string]string{
		// Double dots as part of filename (not path traversal)
		"file..txt":        "file..txt",        // Double dots in filename
		"file...txt":       "file...txt",       // Triple dots in filename
		"..file.txt":       "..file.txt",       // Dots at start of filename
		"file..":           "file..",           // Dots at end of filename
		"dir/file..txt":    "dir/file..txt",    // Double dots in nested filename
		"my..secret..file": "my..secret..file", // Multiple double dots in filename

		// Complex path cleaning
		"a//b":  "a/b", // Collapse multiple slashes
		"a///b": "a/b", // Collapse multiple slashes
		"a/b/":  "a/b", // Remove trailing slash
		"a/b//": "a/b", // Remove trailing slashes

		// Very long keys (should still work)
		strings.Repeat("a", 100):                              strings.Repeat("a", 100),
		"long/" + strings.Repeat("path/", 50) + "file.txt":    "long/" + strings.Repeat("path/", 50) + "file.txt",
		strings.Repeat("very-long-filename-", 10) + ".txt":    strings.Repeat("very-long-filename-", 10) + ".txt",
		"deep/" + strings.Repeat("nested/", 100) + "file.txt": "deep/" + strings.Repeat("nested/", 100) + "file.txt",
	}

	for input, expected := range edgeCases {
		t.Run(input, func(t *testing.T) {
			result, err := CleanKey(input)
			if err != nil {
				t.Fatalf("Expected no error for %q, got %v", input, err)
			}
			if result != expected {
				t.Errorf("Expected %q, got %q", expected, result)
			}
		})
	}
}

func TestCleanKey_PathTraversalAttempts(t *testing.T) {
	// Test cases for literal ASCII path traversal (these should be blocked)
	blockedKeys := []string{
		"../../../etc/passwd",
		"../secret.txt",
		"subdir/../../../secret.txt",
		"valid/path/../../../secret.txt",
		"docs/../config/../../../etc/passwd",
		"uploads/../../../database.db",
		"dir1/dir2/../../../etc/passwd",
		"a/b/c/d/../../../../../secret.txt",
	}

	for _, key := range blockedKeys {
		t.Run("blocked_"+key, func(t *testing.T) {
			result, err := CleanKey(key)
			if err == nil {
				t.Fatalf("Expected error for path traversal key %q, but got result %q", key, result)
			}

			// The error should mention path traversal
			errStr := err.Error()
			if !strings.Contains(errStr, "traversal") {
				t.Errorf("Expected error message to mention 'traversal' for %q, got: %s", key, errStr)
			}
		})
	}

	// Test cases for encoded/alternative traversal forms (these are treated as literal strings)
	// The assumption is that storage backends will handle URL decoding/normalization
	allowedKeys := map[string]string{
		"..\\..\\..\\windows\\system32\\config\\sam": "..\\..\\..\\windows\\system32\\config\\sam", // Windows style (literal backslashes)
		"..%2f..%2f..%2fetc%2fpasswd":                "..%2f..%2f..%2fetc%2fpasswd",                // URL encoded (literal)
		"..%5c..%5c..%5cwindows":                     "..%5c..%5c..%5cwindows",                     // URL encoded backslashes (literal)
		"..%252f..%252f..%252fetc%252fpasswd":        "..%252f..%252f..%252fetc%252fpasswd",        // Double encoded (literal)
		"．．／．．／．．／etc／passwd":                        "．．／．．／．．／etc／passwd",                        // Full-width characters (literal)
	}

	for input, expected := range allowedKeys {
		t.Run("allowed_"+input, func(t *testing.T) {
			result, err := CleanKey(input)
			if err != nil {
				t.Fatalf("Expected no error for encoded key %q, got %v", input, err)
			}
			if result != expected {
				t.Errorf("Expected %q, got %q", expected, result)
			}
		})
	}
}

func TestCleanKey_ControlCharacterPositions(t *testing.T) {
	// Test control characters at different positions
	controlChars := []byte{0x00, 0x01, 0x08, 0x09, 0x0A, 0x0D, 0x1B, 0x1F, 0x7F}

	for _, char := range controlChars {
		// At beginning
		key := string(char) + "file.txt"
		t.Run(string(char)+"_beginning", func(t *testing.T) {
			_, err := CleanKey(key)
			if err == nil {
				t.Errorf("Expected error for control character 0x%02X at beginning", char)
			}
		})

		// In middle
		key = "file" + string(char) + ".txt"
		t.Run(string(char)+"_middle", func(t *testing.T) {
			_, err := CleanKey(key)
			if err == nil {
				t.Errorf("Expected error for control character 0x%02X in middle", char)
			}
		})

		// At end
		key = "file.txt" + string(char)
		t.Run(string(char)+"_end", func(t *testing.T) {
			_, err := CleanKey(key)
			if err == nil {
				t.Errorf("Expected error for control character 0x%02X at end", char)
			}
		})
	}
}

func TestValidateKey(t *testing.T) {
	// Test valid key
	err := ValidateKey("valid/file.txt")
	if err != nil {
		t.Errorf("Expected no error for valid key, got %v", err)
	}

	// Test invalid key
	err = ValidateKey("../invalid.txt")
	if err == nil {
		t.Error("Expected error for invalid key")
	}
}

func TestMustCleanKey(t *testing.T) {
	// Test valid key
	result := MustCleanKey("  valid/file.txt  ")
	if result != "valid/file.txt" {
		t.Errorf("Expected 'valid/file.txt', got %q", result)
	}

	// Test that invalid key panics
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic for invalid key")
		}
	}()
	MustCleanKey("../invalid.txt")
}

func TestCleanKey_ErrorStructure(t *testing.T) {
	_, err := CleanKey("")

	if err == nil {
		t.Fatal("Expected error")
	}

	omnistoreErr := AsErr(err)
	if omnistoreErr == nil {
		t.Fatal("Expected omnistore.Error")
	}

	if omnistoreErr.Op != "CleanKey" {
		t.Errorf("Expected Op to be 'CleanKey', got %s", omnistoreErr.Op)
	}

	if omnistoreErr.Bucket != "" {
		t.Errorf("Expected empty Bucket, got %s", omnistoreErr.Bucket)
	}

	if omnistoreErr.Key != "" {
		t.Errorf("Expected empty Key, got %s", omnistoreErr.Key)
	}
}

// Helper method to check if an error is an omnistore.Error
func (e *Error) IsOmnistoreError() bool {
	return e != nil
}

func BenchmarkCleanKey(b *testing.B) {
	testKeys := []string{
		"simple.txt",
		"path/to/file.txt",
		"//double//slash.txt",
		"/leading/slash.txt",
		"  spaced.txt  ",
		"deep/nested/path/to/file.txt",
		strings.Repeat("long/", 100) + "file.txt",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		key := testKeys[i%len(testKeys)]
		_, _ = CleanKey(key)
	}
}

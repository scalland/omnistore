package omnistore

import (
	"fmt"
	"strings"
)

// CleanKey validates and normalizes an object key to ensure it's safe for use
// across different storage backends. It applies the following rules:
//
//   - Removes leading slashes (/) to prevent absolute path issues
//   - Collapses multiple consecutive slashes (//) into single slashes
//   - Rejects keys containing ".." path traversal attempts
//   - Forbids ASCII control characters (0x00-0x1F and 0x7F)
//   - Trims leading and trailing space characters only (preserving tabs/newlines for detection)
//   - Ensures the resulting key is not empty after cleaning
//
// Returns the cleaned key or an error if the key violates security rules.
func CleanKey(key string) (string, error) {
	if key == "" {
		return "", &Error{
			Op:  "CleanKey",
			Err: fmt.Errorf("key cannot be empty"),
		}
	}

	// Check for control characters FIRST (before trimming)
	for i, r := range key {
		if r <= 0x1F || r == 0x7F {
			return "", &Error{
				Op:  "CleanKey",
				Err: fmt.Errorf("key contains control character at position %d (0x%02X)", i, r),
			}
		}
	}

	// Trim only space characters (0x20), not all whitespace
	// This preserves tabs and newlines so they get caught by control character check
	key = strings.Trim(key, " ")

	// Check for empty key after trimming spaces
	if key == "" {
		return "", &Error{
			Op:  "CleanKey",
			Err: fmt.Errorf("key cannot be empty or only spaces"),
		}
	}

	// Check for path traversal BEFORE cleaning - we want to reject these outright
	if strings.Contains(key, "..") {
		// Check if it's a legitimate ".." as part of a filename (not a path component)
		parts := strings.Split(key, "/")
		for _, part := range parts {
			if part == ".." {
				return "", &Error{
					Op:  "CleanKey",
					Err: fmt.Errorf("key contains path traversal component"),
				}
			}
		}
	}

	// Remove leading slashes to prevent absolute path issues
	key = strings.TrimLeft(key, "/")

	// Remove leading spaces that may have been exposed after slash removal
	key = strings.TrimLeft(key, " ")

	// Check for empty key after removing leading slashes and spaces
	if key == "" {
		return "", &Error{
			Op:  "CleanKey",
			Err: fmt.Errorf("key cannot consist only of slashes"),
		}
	}

	// Collapse multiple slashes manually (safer than path.Clean)
	for strings.Contains(key, "//") {
		key = strings.ReplaceAll(key, "//", "/")
	}

	// Remove trailing slashes and spaces together in a loop until stable
	for {
		oldKey := key
		key = strings.TrimRight(key, "/ ")
		if key == oldKey {
			break
		}
	}

	// Final check for empty key
	if key == "" {
		return "", &Error{
			Op:  "CleanKey",
			Err: fmt.Errorf("key resolves to empty after cleaning"),
		}
	}

	// Check for current directory reference after all cleaning
	if key == "." || strings.HasPrefix(key, "./") || strings.HasSuffix(key, "/.") || strings.Contains(key, "/./") {
		return "", &Error{
			Op:  "CleanKey",
			Err: fmt.Errorf("key contains current directory reference"),
		}
	}

	return key, nil
}

// ValidateKey is a convenience function that validates a key without returning
// the cleaned version. It's useful when you want to ensure a key is valid
// without modifying it.
func ValidateKey(key string) error {
	_, err := CleanKey(key)
	return err
}

// MustCleanKey is like CleanKey but panics if the key is invalid.
// It should only be used when you're certain the key is valid (e.g., constants).
func MustCleanKey(key string) string {
	cleaned, err := CleanKey(key)
	if err != nil {
		panic(fmt.Sprintf("invalid key %q: %v", key, err))
	}
	return cleaned
}

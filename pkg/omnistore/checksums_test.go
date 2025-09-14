package omnistore_test

import (
	"testing"

	"github.com/scalland/omnistore/pkg/omnistore"
)

func TestNormalizeETag(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{"With Quotes", `"d41d8cd98f00b204e9800998ecf8427e"`, "d41d8cd98f00b204e9800998ecf8427e"},
		{"Without Quotes", "d41d8cd98f00b204e9800998ecf8427e", "d41d8cd98f00b204e9800998ecf8427e"},
		{"Multipart ETag", `"d41d8cd98f00b204e9800998ecf8427e-1"`, "d41d8cd98f00b204e9800998ecf8427e-1"},
		{"Empty String", "", ""},
		{"Just Quotes", `""`, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := omnistore.NormalizeETag(tc.input); got != tc.expected {
				t.Errorf("NormalizeETag(%q) = %q; want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestIsMD5(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected bool
	}{
		{"Valid MD5", "d41d8cd98f00b204e9800998ecf8427e", true},
		{"Valid MD5 Uppercase", "D41D8CD98F00B204E9800998ECF8427E", true},
		{"S3 Multipart ETag", "d41d8cd98f00b204e9800998ecf8427e-1", false},
		{"Too Short", "d41d8cd98f00b204e9800998ecf8427", false},
		{"Too Long", "d41d8cd98f00b204e9800998ecf8427e1", false},
		{"Non-Hex Characters", "g41d8cd98f00b204e9800998ecf8427e", false},
		{"Empty String", "", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := omnistore.IsMD5(tc.input); got != tc.expected {
				t.Errorf("IsMD5(%q) = %v; want %v", tc.input, got, tc.expected)
			}
		})
	}
}

func TestIsS3MultipartETag(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected bool
	}{
		{"Valid Multipart ETag", "d41d8cd98f00b204e9800998ecf8427e-1", true},
		{"Multipart ETag with more digits", "a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4-123", true},
		{"Single Part ETag (MD5)", "d41d8cd98f00b204e9800998ecf8427e", false},
		{"Empty String", "", false},
		{"Just a hyphen", "-", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := omnistore.IsS3MultipartETag(tc.input); got != tc.expected {
				t.Errorf("IsS3MultipartETag(%q) = %v; want %v", tc.input, got, tc.expected)
			}
		})
	}
}

func TestIsSHA256(t *testing.T) {
	validSHA256 := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if !omnistore.IsSHA256(validSHA256) {
		t.Errorf("IsSHA256(%q) = false; want true", validSHA256)
	}

	invalidSHA256 := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b85" // Too short
	if omnistore.IsSHA256(invalidSHA256) {
		t.Errorf("IsSHA256(%q) = true; want false", invalidSHA256)
	}
}

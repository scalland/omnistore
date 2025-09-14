package omnistore

import (
	"regexp"
	"strings"
)

var (
	isHex = regexp.MustCompile(`^[a-fA-F0-9]+$`).MatchString
)

// NormalizeETag removes common ETag quoting characters (like double quotes)
// from the beginning and end of the string.
func NormalizeETag(etag string) string {
	return strings.Trim(etag, "\"")
}

// IsMD5 checks if a string is a 32-character hexadecimal string,
// which is the format of an MD5 hash. It specifically excludes S3-style
// multipart ETags, which contain a hyphen.
func IsMD5(s string) bool {
	return len(s) == 32 && isHex(s) && !strings.Contains(s, "-")
}

// IsSHA256 checks if a string is a 64-character hexadecimal string,
// which is the format of a SHA256 hash.
func IsSHA256(s string) bool {
	return len(s) == 64 && isHex(s)
}

// IsS3MultipartETag checks if an ETag string matches the format used by
// S3 for objects uploaded in multiple parts. These ETags are not a simple
// MD5 hash of the object content. They typically look like
// "hash-part_count".
func IsS3MultipartETag(etag string) bool {
	// S3 multipart ETags are a hash of concatenated part hashes, followed by a hyphen
	// and the number of parts. The presence of a hyphen is a reliable indicator.
	// We also check that it's not just a hyphen.
	return strings.Contains(etag, "-") && len(etag) > 1
}

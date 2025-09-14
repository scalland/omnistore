package s3

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// POSTPolicy represents a pre-signed POST policy for browser direct uploads.
type POSTPolicy struct {
	// Policy document (base64 encoded JSON)
	Policy string

	// Signature for the policy
	Signature string

	// Form fields required for the POST request
	FormFields map[string]string

	// Upload URL
	URL string

	// Expiration time
	Expiration time.Time
}

// POSTPolicyOptions configures the generated POST policy.
type POSTPolicyOptions struct {
	// Bucket name
	Bucket string

	// Object key or key prefix
	Key string

	// Expiration time for the policy (default: 1 hour)
	Expiration time.Duration

	// Content type restrictions
	ContentType string

	// Minimum file size (in bytes)
	MinSize int64

	// Maximum file size (in bytes)
	MaxSize int64

	// Success redirect URL after upload
	SuccessActionRedirect string

	// Success status code (default: 201)
	SuccessActionStatus string

	// Additional conditions to include in the policy
	Conditions []PolicyCondition

	// Whether to allow any key with the given prefix
	AllowKeyPrefix bool
}

// PolicyCondition represents a condition in the POST policy.
type PolicyCondition struct {
	// Field name (e.g., "content-type", "key")
	Field string

	// Operator ("eq", "starts-with", "content-length-range")
	Operator string

	// Values for the condition
	Values []string
}

// GeneratePOSTPolicy creates a pre-signed POST policy for browser direct uploads.
// This allows browsers to upload directly to S3 without going through your server.
func (c *Client) GeneratePOSTPolicy(opts *POSTPolicyOptions) (*POSTPolicy, error) {
	if opts.Bucket == "" {
		return nil, fmt.Errorf("bucket is required")
	}

	// Set defaults
	if opts.Expiration == 0 {
		opts.Expiration = 1 * time.Hour
	}
	if opts.SuccessActionStatus == "" {
		opts.SuccessActionStatus = "201"
	}

	expiration := time.Now().UTC().Add(opts.Expiration)

	// Build policy document
	policy := buildPolicyDocument(opts, expiration)

	// Encode policy as base64
	policyB64 := base64.StdEncoding.EncodeToString([]byte(policy))

	// Generate signature
	signature := c.signPolicy(policyB64)

	// Build form fields
	formFields := map[string]string{
		"key":                   opts.Key,
		"AWSAccessKeyId":        c.config.AccessKeyID,
		"policy":                policyB64,
		"signature":             signature,
		"success_action_status": opts.SuccessActionStatus,
	}

	if opts.ContentType != "" {
		formFields["Content-Type"] = opts.ContentType
	}

	if opts.SuccessActionRedirect != "" {
		formFields["success_action_redirect"] = opts.SuccessActionRedirect
	}

	// Build upload URL
	var url string
	if c.config.Endpoint != "" {
		// Custom endpoint (e.g., MinIO)
		url = fmt.Sprintf("%s/%s", strings.TrimRight(c.config.Endpoint, "/"), opts.Bucket)
	} else {
		// AWS S3
		if c.config.ForcePathStyle {
			url = fmt.Sprintf("https://s3.%s.amazonaws.com/%s", c.region, opts.Bucket)
		} else {
			url = fmt.Sprintf("https://%s.s3.%s.amazonaws.com", opts.Bucket, c.region)
		}
	}

	return &POSTPolicy{
		Policy:     policyB64,
		Signature:  signature,
		FormFields: formFields,
		URL:        url,
		Expiration: expiration,
	}, nil
}

// buildPolicyDocument creates the JSON policy document for POST uploads.
func buildPolicyDocument(opts *POSTPolicyOptions, expiration time.Time) string {
	conditions := []string{
		fmt.Sprintf(`{"bucket": "%s"}`, opts.Bucket),
		fmt.Sprintf(`["eq", "$success_action_status", "%s"]`, opts.SuccessActionStatus),
	}

	// Key condition
	if opts.AllowKeyPrefix {
		conditions = append(conditions, fmt.Sprintf(`["starts-with", "$key", "%s"]`, opts.Key))
	} else {
		conditions = append(conditions, fmt.Sprintf(`{"key": "%s"}`, opts.Key))
	}

	// Content type condition
	if opts.ContentType != "" {
		conditions = append(conditions, fmt.Sprintf(`{"Content-Type": "%s"}`, opts.ContentType))
	}

	// File size conditions
	if opts.MinSize > 0 || opts.MaxSize > 0 {
		minSize := opts.MinSize
		maxSize := opts.MaxSize
		if maxSize == 0 {
			maxSize = 10 * 1024 * 1024 * 1024 // 10GB default max
		}
		conditions = append(conditions, fmt.Sprintf(`["content-length-range", %d, %d]`, minSize, maxSize))
	}

	// Success redirect condition
	if opts.SuccessActionRedirect != "" {
		conditions = append(conditions, fmt.Sprintf(`{"success_action_redirect": "%s"}`, opts.SuccessActionRedirect))
	}

	// Additional custom conditions
	for _, condition := range opts.Conditions {
		switch condition.Operator {
		case "eq":
			if len(condition.Values) >= 1 {
				conditions = append(conditions, fmt.Sprintf(`{"%s": "%s"}`, condition.Field, condition.Values[0]))
			}
		case "starts-with":
			if len(condition.Values) >= 1 {
				conditions = append(conditions, fmt.Sprintf(`["starts-with", "$%s", "%s"]`, condition.Field, condition.Values[0]))
			}
		case "content-length-range":
			if len(condition.Values) >= 2 {
				conditions = append(conditions, fmt.Sprintf(`["content-length-range", %s, %s]`, condition.Values[0], condition.Values[1]))
			}
		}
	}

	policy := fmt.Sprintf(`{
  "expiration": "%s",
  "conditions": [
    %s
  ]
}`, expiration.Format("2006-01-02T15:04:05.000Z"), strings.Join(conditions, ",\n    "))

	return policy
}

// signPolicy generates the signature for the POST policy using AWS Signature Version 2.
func (c *Client) signPolicy(policyB64 string) string {
	// AWS Signature Version 2 for POST policies
	h := hmac.New(sha1.New, []byte(c.config.SecretAccessKey))
	h.Write([]byte(policyB64))
	signature := base64.StdEncoding.EncodeToString(h.Sum(nil))
	return signature
}

// Example usage for documentation:
//
// Basic file upload policy:
//   policy, err := s3Client.GeneratePOSTPolicy(&s3.POSTPolicyOptions{
//       Bucket: "my-uploads",
//       Key:    "user-uploads/file.jpg",
//       Expiration: 1 * time.Hour,
//       ContentType: "image/jpeg",
//       MaxSize: 5 * 1024 * 1024, // 5MB max
//   })
//
// Prefix-based upload policy (allows multiple files):
//   policy, err := s3Client.GeneratePOSTPolicy(&s3.POSTPolicyOptions{
//       Bucket: "user-content",
//       Key:    "user123/uploads/",
//       AllowKeyPrefix: true,
//       Expiration: 30 * time.Minute,
//       MaxSize: 10 * 1024 * 1024, // 10MB max
//   })
//
// Policy with custom conditions:
//   policy, err := s3Client.GeneratePOSTPolicy(&s3.POSTPolicyOptions{
//       Bucket: "documents",
//       Key:    "docs/",
//       AllowKeyPrefix: true,
//       Conditions: []s3.PolicyCondition{
//           {
//               Field:    "content-type",
//               Operator: "starts-with",
//               Values:   []string{"application/pdf"},
//           },
//           {
//               Field:    "x-amz-meta-user",
//               Operator: "eq",
//               Values:   []string{"user123"},
//           },
//       },
//   })

// ValidatePOSTSignature validates a signature against a policy for incoming POST requests.
// This is useful for server-side validation of uploads.
func (c *Client) ValidatePOSTSignature(policy, signature string) bool {
	expectedSignature := c.signPolicy(policy)
	return hmac.Equal([]byte(signature), []byte(expectedSignature))
}

// GenerateV4SigningKey generates the signing key for AWS Signature Version 4.
// This is used for more advanced signing scenarios.
func (c *Client) GenerateV4SigningKey(date time.Time) []byte {
	dateKey := hmacSHA256([]byte("AWS4"+c.config.SecretAccessKey), date.Format("20060102"))
	regionKey := hmacSHA256(dateKey, c.region)
	serviceKey := hmacSHA256(regionKey, "s3")
	signingKey := hmacSHA256(serviceKey, "aws4_request")
	return signingKey
}

// hmacSHA256 computes HMAC-SHA256.
func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

// sha256Hash computes SHA256 hash.
func sha256Hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

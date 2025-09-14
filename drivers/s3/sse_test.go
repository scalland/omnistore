package s3

import (
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/scalland/omnistore/pkg/omnistore"
)

func TestApplySSEOptions(t *testing.T) {
	client := &Client{}

	tests := []struct {
		name    string
		opts    *S3PutOptions
		wantSSE types.ServerSideEncryption
		wantKey string
		wantErr bool
	}{
		{
			name:    "No SSE options",
			opts:    &S3PutOptions{},
			wantSSE: "",
			wantErr: false,
		},
		{
			name: "AES256 encryption",
			opts: &S3PutOptions{
				SSE: "AES256",
			},
			wantSSE: types.ServerSideEncryptionAes256,
			wantErr: false,
		},
		{
			name: "KMS encryption without key",
			opts: &S3PutOptions{
				SSE: "aws:kms",
			},
			wantSSE: types.ServerSideEncryptionAwsKms,
			wantErr: false,
		},
		{
			name: "KMS encryption with key",
			opts: &S3PutOptions{
				SSE:         "aws:kms",
				SSEKMSKeyID: "test-key-id",
			},
			wantSSE: types.ServerSideEncryptionAwsKms,
			wantKey: "test-key-id",
			wantErr: false,
		},
		{
			name: "KMS DSSE encryption",
			opts: &S3PutOptions{
				SSE:         "aws:kms:dsse",
				SSEKMSKeyID: "test-dsse-key",
			},
			wantSSE: types.ServerSideEncryptionAwsKmsDsse,
			wantKey: "test-dsse-key",
			wantErr: false,
		},
		{
			name: "Invalid SSE method",
			opts: &S3PutOptions{
				SSE: "invalid",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := &s3.PutObjectInput{
				Bucket: aws.String("test-bucket"),
				Key:    aws.String("test-key"),
			}

			err := client.applySSEOptions(input, tt.opts)

			if tt.wantErr {
				if err == nil {
					t.Error("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			if tt.wantSSE != "" {
				if input.ServerSideEncryption != tt.wantSSE {
					t.Errorf("Expected SSE %v, got %v", tt.wantSSE, input.ServerSideEncryption)
				}
			}

			if tt.wantKey != "" {
				if input.SSEKMSKeyId == nil || *input.SSEKMSKeyId != tt.wantKey {
					t.Errorf("Expected KMS key %q, got %v", tt.wantKey, aws.ToString(input.SSEKMSKeyId))
				}
			}
		})
	}
}

func TestProgressReader(t *testing.T) {
	data := "hello world"
	reader := strings.NewReader(data)

	var transferred int64
	progressReader := &progressReader{
		reader: reader,
		progress: func(n int64) {
			transferred = n
		},
	}

	buffer := make([]byte, 5)
	n, err := progressReader.Read(buffer)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if n != 5 {
		t.Errorf("Expected to read 5 bytes, got %d", n)
	}

	if transferred != 5 {
		t.Errorf("Expected progress callback with 5, got %d", transferred)
	}

	if string(buffer) != "hello" {
		t.Errorf("Expected 'hello', got %q", string(buffer))
	}

	// Read remaining data
	buffer = make([]byte, 10)
	n, err = progressReader.Read(buffer)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if n != 6 {
		t.Errorf("Expected to read 6 bytes, got %d", n)
	}

	if transferred != 11 {
		t.Errorf("Expected progress callback with 11, got %d", transferred)
	}
}

func TestS3PutOptionsEmbedding(t *testing.T) {
	// Test that S3PutOptions properly embeds omnistore.PutOptions
	opts := &S3PutOptions{
		PutOptions: &omnistore.PutOptions{
			ContentType: "application/json",
			Metadata: map[string]string{
				"author": "test",
			},
			IfNoneMatch: true,
		},
		SSE:         "aws:kms",
		SSEKMSKeyID: "test-key",
	}

	// Verify embedded fields are accessible
	if opts.PutOptions.ContentType != "application/json" {
		t.Error("ContentType not properly embedded")
	}

	if opts.PutOptions.Metadata["author"] != "test" {
		t.Error("Metadata not properly embedded")
	}

	if !opts.PutOptions.IfNoneMatch {
		t.Error("IfNoneMatch not properly embedded")
	}

	// Verify S3-specific fields
	if opts.SSE != "aws:kms" {
		t.Error("SSE field not set correctly")
	}

	if opts.SSEKMSKeyID != "test-key" {
		t.Error("SSEKMSKeyID field not set correctly")
	}
}

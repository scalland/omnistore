package stream

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"
)

func TestTeeHash_MD5(t *testing.T) {
	testData := "hello world"
	expected := "5eb63bbbe01eeed093cb22bb8f5acdc3" // Known MD5 of "hello world"

	reader := strings.NewReader(testData)
	teeReader, checksum, err := TeeHash(reader, "md5")
	if err != nil {
		t.Fatalf("TeeHash failed: %v", err)
	}

	// Initially, checksum should be empty
	if *checksum != "" {
		t.Errorf("Initial checksum should be empty, got %q", *checksum)
	}

	// Read all data
	data, err := io.ReadAll(teeReader)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	// Verify the data is unchanged
	if string(data) != testData {
		t.Errorf("Data mismatch: expected %q, got %q", testData, string(data))
	}

	// Verify the checksum
	if *checksum != expected {
		t.Errorf("Checksum mismatch: expected %q, got %q", expected, *checksum)
	}
}

func TestTeeHash_SHA256(t *testing.T) {
	testData := "hello world"
	expected := "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9" // Known SHA256 of "hello world"

	reader := strings.NewReader(testData)
	teeReader, checksum, err := TeeHash(reader, "sha256")
	if err != nil {
		t.Fatalf("TeeHash failed: %v", err)
	}

	// Initially, checksum should be empty
	if *checksum != "" {
		t.Errorf("Initial checksum should be empty, got %q", *checksum)
	}

	// Read all data
	data, err := io.ReadAll(teeReader)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	// Verify the data is unchanged
	if string(data) != testData {
		t.Errorf("Data mismatch: expected %q, got %q", testData, string(data))
	}

	// Verify the checksum
	if *checksum != expected {
		t.Errorf("Checksum mismatch: expected %q, got %q", expected, *checksum)
	}
}

func TestTeeHash_UnsupportedAlgorithm(t *testing.T) {
	reader := strings.NewReader("test")
	_, _, err := TeeHash(reader, "unsupported")
	if err == nil {
		t.Errorf("Expected error for unsupported algorithm")
	}

	expectedMsg := "unsupported hash algorithm: unsupported"
	if err.Error() != expectedMsg {
		t.Errorf("Error message mismatch: expected %q, got %q", expectedMsg, err.Error())
	}
}

func TestTeeHash_EmptyData(t *testing.T) {
	// Test MD5 with empty data
	reader := strings.NewReader("")
	teeReader, checksum, err := TeeHash(reader, "md5")
	if err != nil {
		t.Fatalf("TeeHash failed: %v", err)
	}

	data, err := io.ReadAll(teeReader)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	if len(data) != 0 {
		t.Errorf("Expected empty data, got %d bytes", len(data))
	}

	expected := "d41d8cd98f00b204e9800998ecf8427e" // MD5 of empty string
	if *checksum != expected {
		t.Errorf("Checksum mismatch: expected %q, got %q", expected, *checksum)
	}
}

func TestTeeHash_PartialRead(t *testing.T) {
	testData := "hello world"
	reader := strings.NewReader(testData)
	teeReader, checksum, err := TeeHash(reader, "md5")
	if err != nil {
		t.Fatalf("TeeHash failed: %v", err)
	}

	// Read only part of the data
	buffer := make([]byte, 5)
	n, err := teeReader.Read(buffer)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	if n != 5 {
		t.Errorf("Expected to read 5 bytes, got %d", n)
	}
	if string(buffer) != "hello" {
		t.Errorf("Expected 'hello', got %q", string(buffer))
	}

	// Checksum should still be empty since we haven't reached EOF
	if *checksum != "" {
		t.Errorf("Checksum should be empty during partial read, got %q", *checksum)
	}

	// Read the rest
	remaining, err := io.ReadAll(teeReader)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	if string(remaining) != " world" {
		t.Errorf("Expected ' world', got %q", string(remaining))
	}

	// Now checksum should be complete
	expected := "5eb63bbbe01eeed093cb22bb8f5acdc3" // MD5 of "hello world"
	if *checksum != expected {
		t.Errorf("Final checksum mismatch: expected %q, got %q", expected, *checksum)
	}
}

func TestTeeHash_SmallBuffers(t *testing.T) {
	testCases := []struct {
		name     string
		data     string
		algo     string
		expected string
	}{
		{
			name:     "small string md5",
			data:     "a",
			algo:     "md5",
			expected: "0cc175b9c0f1b6a831c399e269772661",
		},
		{
			name:     "small string sha256",
			data:     "a",
			algo:     "sha256",
			expected: "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb",
		},
		{
			name:     "three chars md5",
			data:     "abc",
			algo:     "md5",
			expected: "900150983cd24fb0d6963f7d28e17f72",
		},
		{
			name:     "three chars sha256",
			data:     "abc",
			algo:     "sha256",
			expected: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := strings.NewReader(tc.data)
			teeReader, checksum, err := TeeHash(reader, tc.algo)
			if err != nil {
				t.Fatalf("TeeHash failed: %v", err)
			}

			// Read data byte by byte to test small buffer behavior
			var result []byte
			buffer := make([]byte, 1)
			for {
				n, err := teeReader.Read(buffer)
				if n > 0 {
					result = append(result, buffer[:n]...)
				}
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("Read failed: %v", err)
				}
			}

			if string(result) != tc.data {
				t.Errorf("Data mismatch: expected %q, got %q", tc.data, string(result))
			}

			if *checksum != tc.expected {
				t.Errorf("Checksum mismatch: expected %q, got %q", tc.expected, *checksum)
			}
		})
	}
}

func TestTeeHash_VerifyAgainstStandardLibrary(t *testing.T) {
	testData := "The quick brown fox jumps over the lazy dog"

	// Test MD5
	t.Run("MD5", func(t *testing.T) {
		// Calculate expected checksum using standard library
		hasher := md5.New()
		hasher.Write([]byte(testData))
		expected := hex.EncodeToString(hasher.Sum(nil))

		// Calculate using TeeHash
		reader := strings.NewReader(testData)
		teeReader, checksum, err := TeeHash(reader, "md5")
		if err != nil {
			t.Fatalf("TeeHash failed: %v", err)
		}

		_, err = io.ReadAll(teeReader)
		if err != nil {
			t.Fatalf("ReadAll failed: %v", err)
		}

		if *checksum != expected {
			t.Errorf("MD5 checksum mismatch: expected %q, got %q", expected, *checksum)
		}
	})

	// Test SHA256
	t.Run("SHA256", func(t *testing.T) {
		// Calculate expected checksum using standard library
		hasher := sha256.New()
		hasher.Write([]byte(testData))
		expected := hex.EncodeToString(hasher.Sum(nil))

		// Calculate using TeeHash
		reader := strings.NewReader(testData)
		teeReader, checksum, err := TeeHash(reader, "sha256")
		if err != nil {
			t.Fatalf("TeeHash failed: %v", err)
		}

		_, err = io.ReadAll(teeReader)
		if err != nil {
			t.Fatalf("ReadAll failed: %v", err)
		}

		if *checksum != expected {
			t.Errorf("SHA256 checksum mismatch: expected %q, got %q", expected, *checksum)
		}
	})
}

// mockReadCloser implements io.ReadCloser for testing.
type mockReadCloser struct {
	reader io.Reader
	closed bool
}

func (m *mockReadCloser) Read(p []byte) (n int, err error) {
	if m.closed {
		return 0, io.ErrClosedPipe
	}
	return m.reader.Read(p)
}

func (m *mockReadCloser) Close() error {
	m.closed = true
	return nil
}

func TestLimitedReadCloser_WithinLimit(t *testing.T) {
	testData := "hello world"
	rc := &mockReadCloser{reader: strings.NewReader(testData)}
	limited := LimitedReadCloser(rc, 20) // Limit larger than data

	data, err := io.ReadAll(limited)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	if string(data) != testData {
		t.Errorf("Data mismatch: expected %q, got %q", testData, string(data))
	}

	// Close should work
	err = limited.Close()
	if err != nil {
		t.Errorf("Close failed: %v", err)
	}

	if !rc.closed {
		t.Errorf("Underlying reader should be closed")
	}
}

func TestLimitedReadCloser_ExceedsLimit(t *testing.T) {
	testData := "hello world"
	rc := &mockReadCloser{reader: strings.NewReader(testData)}
	limited := LimitedReadCloser(rc, 5) // Limit smaller than data

	buffer := make([]byte, 3)
	// First read should succeed
	n, err := limited.Read(buffer)
	if err != nil {
		t.Fatalf("First read failed: %v", err)
	}
	if n != 3 {
		t.Errorf("Expected to read 3 bytes, got %d", n)
	}
	if string(buffer) != "hel" {
		t.Errorf("Expected 'hel', got %q", string(buffer))
	}

	// Second read should succeed (2 more bytes to reach limit)
	n, err = limited.Read(buffer)
	if err != nil {
		t.Fatalf("Second read failed: %v", err)
	}
	if n != 2 {
		t.Errorf("Expected to read 2 bytes, got %d", n)
	}
	if string(buffer[:n]) != "lo" {
		t.Errorf("Expected 'lo', got %q", string(buffer[:n]))
	}

	// Third read should return ErrUnexpectedEOF
	n, err = limited.Read(buffer)
	if err != io.ErrUnexpectedEOF {
		t.Errorf("Expected ErrUnexpectedEOF, got %v", err)
	}
	if n != 0 {
		t.Errorf("Expected to read 0 bytes, got %d", n)
	}
}

func TestLimitedReadCloser_ZeroLimit(t *testing.T) {
	testData := "hello"
	rc := &mockReadCloser{reader: strings.NewReader(testData)}
	limited := LimitedReadCloser(rc, 0) // Zero limit

	buffer := make([]byte, 10)
	n, err := limited.Read(buffer)
	if err != io.ErrUnexpectedEOF {
		t.Errorf("Expected ErrUnexpectedEOF, got %v", err)
	}
	if n != 0 {
		t.Errorf("Expected to read 0 bytes, got %d", n)
	}
}

func TestLimitedReadCloser_EmptyData(t *testing.T) {
	rc := &mockReadCloser{reader: strings.NewReader("")}
	limited := LimitedReadCloser(rc, 10)

	data, err := io.ReadAll(limited)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	if len(data) != 0 {
		t.Errorf("Expected empty data, got %d bytes", len(data))
	}
}

func TestLimitedReadCloser_ExceedsLimitWithMoreData(t *testing.T) {
	testData := "hello world"
	rc := &mockReadCloser{reader: strings.NewReader(testData)}
	limited := LimitedReadCloser(rc, 5) // Limit smaller than data

	// Read exactly to the limit
	data, err := io.ReadAll(limited)
	if err != io.ErrUnexpectedEOF {
		t.Fatalf("Expected ErrUnexpectedEOF when more data available, got %v", err)
	}

	if len(data) != 5 {
		t.Errorf("Expected to read 5 bytes, got %d", len(data))
	}
	if string(data) != "hello" {
		t.Errorf("Expected 'hello', got %q", string(data))
	}
}

func TestLimitedReadCloser_ExactLimit(t *testing.T) {
	testData := "hello"
	rc := &mockReadCloser{reader: strings.NewReader(testData)}
	limited := LimitedReadCloser(rc, int64(len(testData))) // Exact limit

	data, err := io.ReadAll(limited)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	if string(data) != testData {
		t.Errorf("Data mismatch: expected %q, got %q", testData, string(data))
	}

	// Another read should return EOF since there's no more data
	buffer := make([]byte, 1)
	n, err := limited.Read(buffer)
	if err != io.EOF {
		t.Errorf("Expected EOF after exact limit with no more data, got %v", err)
	}
	if n != 0 {
		t.Errorf("Expected to read 0 bytes after exact limit, got %d", n)
	}
}

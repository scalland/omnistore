// Package stream provides utilities for streaming data with hashing and size limiting.
package stream

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
)

// TeeHash wraps a reader to calculate a hash of the data as it's read.
// It returns a new reader that behaves identically to the original,
// plus a checksum string that will be populated once the reader is fully consumed.
//
// Supported algorithms: "md5", "sha256"
//
// The returned checksum string will be empty until the reader is fully read.
// For a complete checksum, the caller must read all data from the returned reader.
func TeeHash(r io.Reader, algo string) (io.Reader, *string, error) {
	var hasher hash.Hash

	switch algo {
	case "md5":
		hasher = md5.New()
	case "sha256":
		hasher = sha256.New()
	default:
		return nil, nil, fmt.Errorf("unsupported hash algorithm: %s", algo)
	}

	checksum := ""
	teeReader := &teeHashReader{
		reader:   r,
		hasher:   hasher,
		checksum: &checksum,
	}

	return teeReader, &checksum, nil
}

// teeHashReader implements io.Reader and calculates a hash as data is read.
type teeHashReader struct {
	reader   io.Reader
	hasher   hash.Hash
	checksum *string
	finished bool
}

// Read reads data from the underlying reader and updates the hash.
func (t *teeHashReader) Read(p []byte) (n int, err error) {
	n, err = t.reader.Read(p)
	if n > 0 {
		t.hasher.Write(p[:n])
	}

	// If we've reached EOF, finalize the checksum
	if err == io.EOF && !t.finished {
		t.finished = true
		*t.checksum = hex.EncodeToString(t.hasher.Sum(nil))
	}

	return n, err
}

// LimitedReadCloser wraps a ReadCloser to enforce a maximum read size.
// If more than n bytes are read, subsequent reads will return io.ErrUnexpectedEOF.
// The Close method will be called on the underlying ReadCloser.
func LimitedReadCloser(rc io.ReadCloser, n int64) io.ReadCloser {
	return &limitedReadCloser{
		readCloser: rc,
		remaining:  n,
	}
}

// limitedReadCloser implements io.ReadCloser with size limits.
type limitedReadCloser struct {
	readCloser io.ReadCloser
	remaining  int64
}

// Read reads up to len(p) bytes from the underlying reader, enforcing the size limit.
func (l *limitedReadCloser) Read(p []byte) (n int, err error) {
	if l.remaining <= 0 {
		// Check if the underlying reader has more data
		// If so, return ErrUnexpectedEOF since we've exceeded our limit
		temp := make([]byte, 1)
		n, err := l.readCloser.Read(temp)
		if n > 0 {
			return 0, io.ErrUnexpectedEOF
		}
		return 0, err // Return the underlying error (likely EOF)
	}

	// Limit the read to the remaining bytes
	if int64(len(p)) > l.remaining {
		p = p[:l.remaining]
	}

	n, err = l.readCloser.Read(p)
	l.remaining -= int64(n)

	return n, err
}

// Close closes the underlying ReadCloser.
func (l *limitedReadCloser) Close() error {
	return l.readCloser.Close()
}

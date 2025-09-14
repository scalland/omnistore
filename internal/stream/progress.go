package stream

import (
	"io"

	"github.com/scalland/omnistore/pkg/omnistore"
)

// ProgressReader wraps an io.Reader and calls a progress callback
// periodically as data is read.
type ProgressReader struct {
	reader      io.Reader
	progress    omnistore.ProgressFn
	transferred int64
}

// NewProgressReader creates a new ProgressReader that wraps the given reader
// and calls the progress function with the total bytes transferred.
func NewProgressReader(reader io.Reader, progress omnistore.ProgressFn) *ProgressReader {
	return &ProgressReader{
		reader:   reader,
		progress: progress,
	}
}

// Read implements io.Reader
func (pr *ProgressReader) Read(p []byte) (n int, err error) {
	n, err = pr.reader.Read(p)
	if n > 0 {
		pr.transferred += int64(n)
		if pr.progress != nil {
			pr.progress(pr.transferred)
		}
	}
	return n, err
}

// Close implements io.Closer if the underlying reader supports it
func (pr *ProgressReader) Close() error {
	if closer, ok := pr.reader.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

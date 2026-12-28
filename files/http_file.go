package files

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

const maxDiscardBytes = 1 << 20

var defaultHTTPClient = &http.Client{Timeout: 30 * time.Second}

// HttpFile provides a concrete implementation of the IFile interface for files accessible via HTTP.
// It allows for reading from and writing to URLs, as well as checking for existence and deleting files.
type HttpFile struct {
	uri string
}

// NewHttpFile is a factory method that creates a new HttpFile instance.
func NewHttpFile(uri string) IFile {
	return &HttpFile{uri: uri}
}

// URI returns the resource's URI (in this case, the URL).
func (f *HttpFile) URI() string {
	return f.uri
}

// Close releases any resources associated with the file. For HttpFile, this is a no-op.
func (f *HttpFile) Close() error {
	return nil
}

// Read is not supported for HttpFile; use ReadAll or Copy instead.
func (f *HttpFile) Read(p []byte) (int, error) {
	return 0, fmt.Errorf("read not supported, use ReadAll or Copy instead")
}

// Write is not supported for HttpFile; use WriteAll instead.
func (f *HttpFile) Write(p []byte) (int, error) {
	return 0, fmt.Errorf("write not supported, use WriteAll instead")
}

// ReadAll reads the entire content of the file from the HTTP URL into a byte slice.
func (f *HttpFile) ReadAll(ctx context.Context) ([]byte, error) {
	ctx = normalizeContext(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.uri, nil)
	if err != nil {
		return nil, fmt.Errorf("http request error: %w", err)
	}
	resp, err := defaultHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// WriteAll writes a byte slice to the file at the HTTP URL using a POST request.
func (f *HttpFile) WriteAll(ctx context.Context, b []byte) (int, error) {
	ctx = normalizeContext(ctx)
	r := bytes.NewReader(b)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.uri, r)
	if err != nil {
		return 0, err
	}

	resp, err := defaultHTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	// Drain up to maxDiscardBytes to allow connection reuse without unbounded memory usage.
	_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDiscardBytes))
	if err != nil {
		return 0, err
	}

	return len(b), nil
}

// Exists checks if the file exists at the HTTP URL by sending a HEAD request.
func (f *HttpFile) Exists(ctx context.Context) bool {
	ctx = normalizeContext(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, f.uri, nil)
	if err != nil {
		return false
	}

	resp, err := defaultHTTPClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK
}

// Rename is not supported for HttpFile.
func (f *HttpFile) Rename(ctx context.Context, pattern string) (string, error) {
	if err := normalizeContext(ctx).Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("rename not supported for http files")
}

// Delete removes the file at the HTTP URL by sending a DELETE request.
func (f *HttpFile) Delete(ctx context.Context) error {
	ctx = normalizeContext(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, f.uri, nil)
	if err != nil {
		return err
	}

	resp, err := defaultHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDiscardBytes))
	return nil
}

// Copy copies the content of the file from the HTTP URL to an io.WriteCloser.
func (f *HttpFile) Copy(ctx context.Context, wc io.WriteCloser) (int64, error) {
	defer wc.Close()

	ctx = normalizeContext(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.uri, nil)
	if err != nil {
		return 0, fmt.Errorf("http request error: %w", err)
	}
	resp, err := defaultHTTPClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("http get error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	written, err := io.Copy(wc, resp.Body)
	return written, err
}

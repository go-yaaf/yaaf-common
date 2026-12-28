package files

import (
	"context"
	"fmt"
)

// HttpFileStore provides a concrete implementation of the IFileStore interface for files accessible via HTTP.
type HttpFileStore struct {
	uri string
}

// NewHttpFileStore is a factory method that creates a new HttpFileStore instance.
func NewHttpFileStore(uri string) IFileStore {
	return &HttpFileStore{uri: uri}
}

// URI returns the base URI of the file store.
func (f *HttpFileStore) URI() string {
	return f.uri
}

// List is not supported for HttpFileStore.
func (f *HttpFileStore) List(ctx context.Context, filter string) ([]IFile, error) {
	if err := normalizeContext(ctx).Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("list operation is not supported for http file stores")
}

// Apply is not supported for HttpFileStore.
func (f *HttpFileStore) Apply(ctx context.Context, filter string, action func(string)) error {
	if err := normalizeContext(ctx).Err(); err != nil {
		return err
	}
	return fmt.Errorf("apply operation is not supported for http file stores")
}

// Exists checks if a file at a given URI exists.
func (f *HttpFileStore) Exists(ctx context.Context, uri string) bool {
	return NewHttpFile(uri).Exists(ctx)
}

// Delete removes a file at a given URI.
func (f *HttpFileStore) Delete(ctx context.Context, uri string) error {
	return NewHttpFile(uri).Delete(ctx)
}

// Close releases any resources held by the file store. For HttpFileStore, this is a no-op.
func (f *HttpFileStore) Close() error {
	return nil
}

package files

import (
	"context"
	"io"
)

// IFile defines the interface for a file, abstracting the underlying storage mechanism.
// This allows for concrete implementations for various file types, such as local files,
// HTTP-accessible files, or files in cloud storage like Google Cloud Storage (GCS) or AWS S3.
type IFile interface {
	// ReadWriteCloser embeds the io.ReadWriteCloser interface, providing the Read, Write, and Close methods.
	io.ReadWriteCloser

	// URI returns the Uniform Resource Identifier (URI) of the file, including the schema.
	// The schema indicates the type of file storage, e.g., "file" for local files,
	// "gcs" for Google Cloud Storage, or "http" for files accessible via HTTP.
	URI() string

	// Exists checks if the file exists at the specified URI.
	Exists(ctx context.Context) (result bool)

	// Rename changes the name of the file based on a given pattern.
	// The pattern can be an absolute new name or a template that uses parts of the original file name,
	// such as its path, name, or extension. For example, a pattern could be "{path}/{name}_new.{ext}".
	Rename(ctx context.Context, pattern string) (result string, err error)

	// Delete removes the file from its storage.
	Delete(ctx context.Context) (err error)

	// ReadAll reads the entire content of the file into a byte slice.
	ReadAll(ctx context.Context) (b []byte, err error)

	// WriteAll writes a byte slice to the file, overwriting any existing content.
	WriteAll(ctx context.Context, b []byte) (n int, err error)

	// Copy copies the content of the file to an io.WriteCloser.
	Copy(ctx context.Context, wc io.WriteCloser) (written int64, err error)
}

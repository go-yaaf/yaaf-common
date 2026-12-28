package files

import (
	"context"
	"net/url"
	"strings"
)

func normalizeContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// IFileStore defines the interface for a file store, which is a repository for files.
// This interface provides methods for listing, managing, and interacting with files
// in a way that is agnostic to the underlying storage system (e.g., local file system,
// HTTP server, Google Cloud Storage, AWS S3).
type IFileStore interface {
	// URI returns the base Uniform Resource Identifier (URI) of the file store,
	// including the schema (e.g., "file", "gcs", "http").
	URI() string

	// List retrieves a list of files within the store that match a given filter.
	// The filter is typically a regular expression used to match file names.
	List(ctx context.Context, filter string) (result []IFile, err error)

	// Apply executes a given action on each file in the file store that matches a filter.
	// The action is a function that takes the file's URI as a string.
	Apply(ctx context.Context, filter string, action func(string)) error

	// Exists checks if a file with the specified URI exists within the store.
	Exists(ctx context.Context, uri string) (result bool)

	// Delete removes a file with the specified URI from the store.
	Delete(ctx context.Context, uri string) (err error)

	// Close releases any resources associated with the file store, such as network connections.
	Close() error
}

// CombineUri constructs a URI by joining a base URI with one or more path segments.
// It ensures that there are no trailing slashes in the base URI or parts before joining.
func CombineUri(uri string, parts ...string) string {
	uri = strings.TrimSuffix(uri, "/")
	var b strings.Builder
	b.WriteString(uri)
	for _, part := range parts {
		b.WriteByte('/')
		b.WriteString(strings.TrimSuffix(part, "/"))
	}
	return b.String()
}

// GetUriPath extracts the path component from a given URI.
func GetUriPath(uri string) (path string, err error) {
	Url, er := url.Parse(uri)
	if er != nil {
		return "", er
	}
	return Url.Path, nil
}

// ParseUri decomposes a URI into its constituent parts: schema, path, file name, and extension.
func ParseUri(uri string) (schema, path, file, ext string, err error) {
	Url, er := url.Parse(uri)
	if er != nil {
		return "", "", "", "", er
	}

	schema = Url.Scheme
	idx := strings.LastIndex(Url.Path, "/")
	if idx < 0 {
		path = "/"
	} else {
		path = Url.Path[0:idx]
	}

	ide := strings.LastIndex(Url.Path, ".")
	if ide == -1 || ide <= idx {
		file = Url.Path[idx+1:]
	} else {
		file = Url.Path[idx+1 : ide]
		ext = Url.Path[ide+1:]
	}
	return
}

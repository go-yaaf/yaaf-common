package files

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

// LocalFileStore provides a concrete implementation of the IFileStore interface for the local file system.
type LocalFileStore struct {
	uri string
}

// NewLocalFileStore is a factory method that creates a new LocalFileStore instance.
func NewLocalFileStore(uri string) IFileStore {
	return &LocalFileStore{uri: uri}
}

// URI returns the base URI of the file store.
func (f *LocalFileStore) URI() string {
	return f.uri
}

// List retrieves a list of files within the store that match a given regex filter.
func (f *LocalFileStore) List(ctx context.Context, filter string) ([]IFile, error) {
	var files []IFile
	action := func(filePath string) {
		files = append(files, NewLocalFile(filePath))
	}

	if err := f.Apply(ctx, filter, action); err != nil {
		return nil, err
	}
	return files, nil
}

// Apply executes a given action on each file in the file store that matches a regex filter.
func (f *LocalFileStore) Apply(ctx context.Context, filter string, action func(string)) error {
	ctx = normalizeContext(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	if action == nil {
		return nil
	}

	dirPath, err := f.getDirPath()
	if err != nil {
		return err
	}

	regex, err := regexp.Compile(filter)
	if err != nil {
		return fmt.Errorf("invalid filter regex: %w", err)
	}

	return filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if !d.IsDir() && regex.MatchString(path) {
			action("file://" + path)
		}
		return nil
	})
}

// Exists checks if a file exists within the store. The URI can be absolute or relative to the store's base URI.
func (f *LocalFileStore) Exists(ctx context.Context, uri string) bool {
	if normalizeContext(ctx).Err() != nil {
		return false
	}
	fullUri, err := f.resolveAndValidateUri(uri)
	if err != nil {
		return false
	}
	return NewLocalFile(fullUri).Exists(ctx)
}

// Delete removes a file from the store. The URI can be absolute or relative to the store's base URI.
func (f *LocalFileStore) Delete(ctx context.Context, uri string) error {
	if err := normalizeContext(ctx).Err(); err != nil {
		return err
	}
	fullUri, err := f.resolveAndValidateUri(uri)
	if err != nil {
		return err
	}
	return NewLocalFile(fullUri).Delete(ctx)
}

// Close releases any resources held by the file store. For LocalFileStore, this is a no-op.
func (f *LocalFileStore) Close() error {
	return nil
}

// getDirPath extracts the directory path from the store's URI.
func (f *LocalFileStore) getDirPath() (string, error) {
	parsedUrl, err := url.Parse(f.uri)
	if err != nil {
		return "", fmt.Errorf("invalid store URI: %w", err)
	}
	return parsedUrl.Path, nil
}

// resolveAndValidateUri resolves a given URI against the store's base URI and
// ensures the resulting path stays within the store's base directory.
func (f *LocalFileStore) resolveAndValidateUri(uri string) (string, error) {
	baseDir, err := f.getDirPath()
	if err != nil {
		return "", err
	}
	cleanBase := filepath.Clean(baseDir)

	var targetPath string
	if strings.HasPrefix(uri, "file://") {
		parsedTarget, err := url.Parse(uri)
		if err != nil {
			return "", fmt.Errorf("invalid target URI: %w", err)
		}
		targetPath = filepath.Clean(parsedTarget.Path)
	} else {
		relURI := strings.TrimPrefix(uri, "/")
		targetPath = filepath.Clean(filepath.Join(cleanBase, relURI))
	}

	rel, err := filepath.Rel(cleanBase, targetPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path escapes store root: %s", uri)
	}
	return "file://" + targetPath, nil
}

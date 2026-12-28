package files

import (
	"context"
	"io"
	"io/fs"
	"os"
	"strings"
)

// LocalFile provides a concrete implementation of the IFile interface for files on the local file system.
type LocalFile struct {
	uri  string
	file *os.File
}

// NewLocalFile is a factory method that creates a new LocalFile instance.
func NewLocalFile(uri string) IFile {
	return &LocalFile{uri: uri}
}

// URI returns the resource's URI.
func (f *LocalFile) URI() string {
	return f.uri
}

// Close releases the file resource by closing the underlying `os.File`.
func (f *LocalFile) Close() error {
	if f.file != nil {
		err := f.file.Close()
		f.file = nil
		return err
	}
	return nil
}

// Read reads up to len(p) bytes into p.
func (f *LocalFile) Read(p []byte) (int, error) {
	if err := f.openFile(os.O_RDONLY, 0); err != nil {
		return 0, err
	}
	return f.file.Read(p)
}

// Write writes len(p) bytes from p to the underlying data stream.
func (f *LocalFile) Write(p []byte) (int, error) {
	if err := f.openFile(os.O_WRONLY|os.O_CREATE, 0644); err != nil {
		return 0, err
	}
	return f.file.Write(p)
}

// ReadAll reads the entire content of the file into a byte slice.
func (f *LocalFile) ReadAll(ctx context.Context) ([]byte, error) {
	if err := normalizeContext(ctx).Err(); err != nil {
		return nil, err
	}
	path, err := GetUriPath(f.uri)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// WriteAll writes a byte slice to the file, creating it if necessary and overwriting existing content.
func (f *LocalFile) WriteAll(ctx context.Context, b []byte) (int, error) {
	if err := normalizeContext(ctx).Err(); err != nil {
		return 0, err
	}
	path, err := GetUriPath(f.uri)
	if err != nil {
		return 0, err
	}
	err = os.WriteFile(path, b, 0644)
	if err != nil {
		return 0, err
	}
	return len(b), nil
}

// Exists checks if the file exists on the local file system.
func (f *LocalFile) Exists(ctx context.Context) bool {
	if normalizeContext(ctx).Err() != nil {
		return false
	}
	path, err := GetUriPath(f.uri)
	if err != nil {
		return false
	}

	_, err = os.Stat(path)
	return err == nil
}

// Rename changes the name of the file using a specified pattern.
// The pattern can include placeholders like {{path}}, {{file}}, and {{ext}}.
func (f *LocalFile) Rename(ctx context.Context, pattern string) (string, error) {
	if err := normalizeContext(ctx).Err(); err != nil {
		return "", err
	}
	oldPath, err := GetUriPath(f.uri)
	if err != nil {
		return "", err
	}

	_, path, file, ext, err := ParseUri(f.uri)
	if err != nil {
		return "", err
	}

	newPath := strings.ReplaceAll(pattern, "{{path}}", path)
	newPath = strings.ReplaceAll(newPath, "{{file}}", file)
	newPath = strings.ReplaceAll(newPath, "{{ext}}", ext)

	_ = f.Close()
	if err = os.Rename(oldPath, newPath); err != nil {
		return "", err
	}

	f.uri = "file://" + newPath
	return newPath, nil
}

// Delete removes the file from the local file system.
func (f *LocalFile) Delete(ctx context.Context) error {
	if err := normalizeContext(ctx).Err(); err != nil {
		return err
	}
	path, err := GetUriPath(f.uri)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// Copy copies the content of the file to an io.WriteCloser.
func (f *LocalFile) Copy(ctx context.Context, wc io.WriteCloser) (int64, error) {
	defer wc.Close()
	if err := normalizeContext(ctx).Err(); err != nil {
		return 0, err
	}
	if err := f.openFile(os.O_RDONLY, 0); err != nil {
		return 0, err
	}
	defer f.Close()
	return io.Copy(wc, f.file)
}

// openFile ensures that the file is open before any read or write operation.
func (f *LocalFile) openFile(flag int, perm fs.FileMode) error {
	if f.file != nil {
		return nil
	}

	path, err := GetUriPath(f.uri)
	if err != nil {
		return err
	}

	f.file, err = os.OpenFile(path, flag, perm)
	return err
}

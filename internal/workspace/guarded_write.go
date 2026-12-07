package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrDocumentConflict = errors.New("document revision conflict")
	ErrManagedPath      = errors.New("unsafe managed document path")
)

// ReadTaskFile reads one regular task document and returns its SHA-256 digest.
// The path is workspace-relative and may not traverse symlinks.
func ReadTaskFile(ctx context.Context, root, relativePath string) ([]byte, string, error) {
	path, err := taskPath(root, relativePath)
	if err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	raw, err := readRegular(path)
	if err != nil {
		return nil, "", fmt.Errorf("read task document %s: %w", relativePath, err)
	}
	return raw, digestBytes(raw), nil
}

// WriteTaskFile replaces a task document only when expectedDigest still
// matches. It writes and syncs a same-directory temporary file, atomically
// renames it, syncs the directory, and verifies the resulting digest.
func WriteTaskFile(ctx context.Context, root, relativePath, expectedDigest string, contents []byte) (string, error) {
	path, err := taskPath(root, relativePath)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect task document %s: %w", relativePath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: task document must be a regular file", ErrManagedPath)
	}
	current, err := readRegular(path)
	if err != nil {
		return "", fmt.Errorf("read task document before guarded write: %w", err)
	}
	if digestBytes(current) != expectedDigest {
		return "", ErrDocumentConflict
	}
	newDigest := digestBytes(contents)
	dir := filepath.Dir(path)
	temporary, err := os.CreateTemp(dir, ".dyad-task-write-*")
	if err != nil {
		return "", fmt.Errorf("create same-directory task temporary file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(info.Mode().Perm()); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("preserve task document permissions: %w", err)
	}
	if _, err := temporary.Write(contents); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("write guarded task document: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("sync guarded task document: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", fmt.Errorf("close guarded task document: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	latest, err := readRegular(path)
	if err != nil {
		return "", fmt.Errorf("recheck task document before replacement: %w", err)
	}
	if digestBytes(latest) != expectedDigest {
		return "", ErrDocumentConflict
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return "", fmt.Errorf("atomically replace task document: %w", err)
	}
	if err := syncDirectory(dir); err != nil {
		return "", fmt.Errorf("sync task document directory: %w", err)
	}
	written, err := readRegular(path)
	if err != nil {
		return "", fmt.Errorf("verify guarded task document: %w", err)
	}
	if digestBytes(written) != newDigest {
		return "", ErrDocumentConflict
	}
	return newDigest, nil
}

func taskPath(root, relativePath string) (string, error) {
	if filepath.IsAbs(relativePath) || strings.Contains(relativePath, "\\") {
		return "", fmt.Errorf("%w: expected a slash-separated workspace-relative path", ErrManagedPath)
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(relativePath)))
	if clean != relativePath || !strings.HasPrefix(clean, ".dyad/tasks/") || clean == ".dyad/tasks/" {
		return "", fmt.Errorf("%w: path must identify a task under .dyad/tasks", ErrManagedPath)
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	current := absoluteRoot
	for _, part := range strings.Split(clean, "/") {
		current = filepath.Join(current, filepath.FromSlash(part))
		info, err := os.Lstat(current)
		if err != nil {
			return "", fmt.Errorf("inspect managed path %s: %w", clean, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: symlink component in %s", ErrManagedPath, clean)
		}
	}
	return current, nil
}

func digestBytes(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

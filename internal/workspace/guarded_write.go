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
	return readManagedFile(ctx, root, relativePath, "tasks")
}

// WriteTaskFile replaces a task document only when expectedDigest still
// matches. It writes and syncs a same-directory temporary file, atomically
// renames it, syncs the directory, and verifies the resulting digest.
func WriteTaskFile(ctx context.Context, root, relativePath, expectedDigest string, contents []byte) (string, error) {
	path, err := managedDocumentPath(root, relativePath, "tasks")
	if err != nil {
		return "", err
	}
	return writeGuardedFile(ctx, path, expectedDigest, contents, "task", ".dyad-task-write-*")
}

// readManagedFile reads one regular document under .dyad/<dir>/ and returns
// its SHA-256 digest. The path is workspace-relative and may not traverse
// symlinks.
func readManagedFile(ctx context.Context, root, relativePath, dir string) ([]byte, string, error) {
	path, err := managedDocumentPath(root, relativePath, dir)
	if err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	raw, err := readRegular(path)
	if err != nil {
		return nil, "", fmt.Errorf("read %s document %s: %w", dirLabel(dir), relativePath, err)
	}
	return raw, digestBytes(raw), nil
}

// writeManagedFile replaces a document under .dyad/<dir>/ only when
// expectedDigest still matches, using the same same-directory temporary
// file, sync, atomic rename, and digest verification as task writes.
func writeManagedFile(ctx context.Context, root, relativePath, expectedDigest string, contents []byte, dir string) (string, error) {
	path, err := managedDocumentPath(root, relativePath, dir)
	if err != nil {
		return "", err
	}
	label := strings.TrimSuffix(dirLabel(dir), "s")
	return writeGuardedFile(ctx, path, expectedDigest, contents, label, ".dyad-"+label+"-write-*")
}

func writeGuardedFile(ctx context.Context, path, expectedDigest string, contents []byte, label, tempPattern string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect %s document %s: %w", label, path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: %s document must be a regular file", ErrManagedPath, label)
	}
	current, err := readRegular(path)
	if err != nil {
		return "", fmt.Errorf("read %s document before guarded write: %w", label, err)
	}
	if digestBytes(current) != expectedDigest {
		return "", ErrDocumentConflict
	}
	newDigest := digestBytes(contents)
	dir := filepath.Dir(path)
	temporary, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return "", fmt.Errorf("create same-directory %s temporary file: %w", label, err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(info.Mode().Perm()); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("preserve %s document permissions: %w", label, err)
	}
	if _, err := temporary.Write(contents); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("write guarded %s document: %w", label, err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return "", fmt.Errorf("sync guarded %s document: %w", label, err)
	}
	if err := temporary.Close(); err != nil {
		return "", fmt.Errorf("close guarded %s document: %w", label, err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	latest, err := readRegular(path)
	if err != nil {
		return "", fmt.Errorf("recheck %s document before replacement: %w", label, err)
	}
	if digestBytes(latest) != expectedDigest {
		return "", ErrDocumentConflict
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return "", fmt.Errorf("atomically replace %s document: %w", label, err)
	}
	if err := syncDirectory(dir); err != nil {
		return "", fmt.Errorf("sync %s document directory: %w", label, err)
	}
	written, err := readRegular(path)
	if err != nil {
		return "", fmt.Errorf("verify guarded %s document: %w", label, err)
	}
	if digestBytes(written) != newDigest {
		return "", ErrDocumentConflict
	}
	return newDigest, nil
}

func dirLabel(dir string) string {
	switch dir {
	case "tasks":
		return "task"
	case "questions":
		return "question"
	case "decisions":
		return "decision"
	case "releases":
		return "release"
	default:
		return strings.TrimSuffix(dir, "s")
	}
}

func managedDocumentPath(root, relativePath, dir string) (string, error) {
	if filepath.IsAbs(relativePath) || strings.Contains(relativePath, "\\") {
		return "", fmt.Errorf("%w: expected a slash-separated workspace-relative path", ErrManagedPath)
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(relativePath)))
	prefix := ".dyad/" + dir + "/"
	if clean != relativePath || !strings.HasPrefix(clean, prefix) || clean == prefix {
		return "", fmt.Errorf("%w: path must identify a %s document under .dyad/%s", ErrManagedPath, dirLabel(dir), dir)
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

func taskPath(root, relativePath string) (string, error) {
	return managedDocumentPath(root, relativePath, "tasks")
}

func digestBytes(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func initialFiles(title, workspaceID, projectID, contextID string, now time.Time) map[string][]byte {
	timestamp := now.UTC().Format(time.RFC3339)
	projectTitle := strings.Join(strings.Fields(title), " ")
	if projectTitle == "" || projectTitle == "." || projectTitle == string(filepath.Separator) {
		projectTitle = "Untitled project"
	}
	return map[string][]byte{
		"manifest.yaml": []byte("schema: dyad/workspace@1\nid: " + workspaceID + "\ncreated_at: \"" + timestamp + "\"\n"),
		"PROJECT.md":    []byte("---\nschema: dyad/project@1\nid: " + projectID + "\ntitle: " + strconv.Quote(projectTitle) + "\n---\n\n# " + projectTitle + "\n\nDescribe the project's purpose and durable scope here.\n"),
		"CONTEXT.md":    []byte("---\nschema: dyad/context@1\nid: " + contextID + "\nscope: workspace\nparent_id: null\n---\n\n# Workspace context\n\nAdd durable instructions and context that help a fresh agent discover the project.\n"),
		".gitignore":    []byte("/local/\n/cache/\n/index/\n/tmp/\n*.db\n*.sqlite\n*.sqlite-*\n*.log\n*.tmp\n"),
	}
}

func (s *Service) installInitialFiles(root string, files map[string][]byte) error {
	tempDir, err := os.MkdirTemp(root, ".dyad-init-")
	if err != nil {
		return fmt.Errorf("stage initial workspace: %w", err)
	}
	defer os.RemoveAll(tempDir)
	for _, name := range []string{"manifest.yaml", "PROJECT.md", "CONTEXT.md", ".gitignore"} {
		file, err := os.OpenFile(filepath.Join(tempDir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return fmt.Errorf("create staged %s: %w", name, err)
		}
		if _, err := file.Write(files[name]); err != nil {
			file.Close()
			return fmt.Errorf("write staged %s: %w", name, err)
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return fmt.Errorf("sync staged %s: %w", name, err)
		}
		if err := file.Close(); err != nil {
			return fmt.Errorf("close staged %s: %w", name, err)
		}
	}
	if err := os.Chmod(tempDir, 0o755); err != nil {
		return fmt.Errorf("set workspace directory permissions: %w", err)
	}
	if err := syncDirectory(tempDir); err != nil {
		return fmt.Errorf("sync staged workspace: %w", err)
	}
	target := filepath.Join(root, ".dyad")
	if err := os.Rename(tempDir, target); err != nil {
		// Some platforms cannot rename a directory over an existing empty
		// directory. Removing only a rechecked empty target preserves all
		// user data; the fully written staged directory is then installed.
		info, statErr := os.Lstat(target)
		if statErr != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("install workspace without replacing existing data: %w", err)
		}
		entries, readErr := os.ReadDir(target)
		if readErr != nil || len(entries) != 0 {
			return fmt.Errorf("install workspace without replacing existing data: %w", err)
		}
		if removeErr := os.Remove(target); removeErr != nil {
			return fmt.Errorf("replace existing empty workspace directory: %w", removeErr)
		}
		if renameErr := os.Rename(tempDir, target); renameErr != nil {
			_ = os.Mkdir(target, 0o755)
			return fmt.Errorf("install workspace after removing empty directory: %w", renameErr)
		}
	}
	if err := syncDirectory(root); err != nil {
		return fmt.Errorf("sync repository root after workspace install: %w", err)
	}
	return nil
}

func syncDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

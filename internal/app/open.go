package app

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// openAttachmentInSystem reveals a stored file in the desktop file manager.
// Linux opens the containing directory, macOS selects the file in Finder, and
// Windows selects it in Explorer. The command runs inside the caller's
// tea.Cmd, never on the update loop.
func openAttachmentInSystem(ctx context.Context, path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("attachment has no stored path")
	}
	name, args := openCommand(runtime.GOOS, path)
	if err := exec.CommandContext(ctx, name, args...).Run(); err != nil {
		return fmt.Errorf("open file manager: %w", err)
	}
	return nil
}

// openCommand selects the platform's file-manager invocation.
func openCommand(goos, path string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{"-R", path}
	case "windows":
		return "explorer.exe", []string{"/select," + path}
	default:
		return "xdg-open", []string{filepath.Dir(path)}
	}
}

package coordination

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// StateRoot returns the platform user's state root, honoring XDG_STATE_HOME
// on Linux. The new coordinator and its registry live only beneath this root.
func StateRoot() (string, error) {
	if configured := os.Getenv("XDG_STATE_HOME"); configured != "" {
		if !filepath.IsAbs(configured) {
			return "", fmt.Errorf("XDG_STATE_HOME must be an absolute path")
		}
		return filepath.Clean(configured), nil
	}
	if runtime.GOOS == "linux" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve user home for coordinator state: %w", err)
		}
		return filepath.Join(home, ".local", "state"), nil
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user configuration directory: %w", err)
	}
	return filepath.Join(config, "dyad", "state"), nil
}

// CoordinatorStateDir returns the local new-Dyad coordination state root.
func CoordinatorStateDir(stateRoot string) string {
	return filepath.Join(stateRoot, "dyad", "new")
}

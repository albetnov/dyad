package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Paths contains Dyad's XDG-backed storage locations.
type Paths struct {
	ConfigDir      string
	DBPath         string
	AttachmentsDir string
	ExportsDir     string
}

// ResolvePaths resolves Dyad's storage paths from the user's config directory.
// It respects XDG_CONFIG_HOME on Unix and the platform equivalent elsewhere.
func ResolvePaths() (Paths, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("resolve user config dir: %w", err)
	}

	configDir := filepath.Join(base, "dyad")
	return Paths{
		ConfigDir:      configDir,
		DBPath:         filepath.Join(configDir, "dyad.db"),
		AttachmentsDir: filepath.Join(configDir, "attachments"),
		ExportsDir:     filepath.Join(configDir, "exports"),
	}, nil
}

// Ensure creates the config directory if it does not already exist.
func (p Paths) Ensure() error {
	if err := os.MkdirAll(p.ConfigDir, 0o700); err != nil {
		return fmt.Errorf("create config dir %s: %w", p.ConfigDir, err)
	}
	return nil
}

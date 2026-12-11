package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// File is the decoded user configuration file.
type File struct {
	Setup   Setup   `toml:"setup"`
	Archive Archive `toml:"archive"`
}

// Archive is the [archive] section of the user configuration file. It holds
// per-user overrides for the dyad doctor archive suggestion (DEC-132);
// every field is optional and nil means "no override".
type Archive struct {
	// Suggest enables the doctor archive-compaction suggestion when true.
	Suggest *bool `toml:"suggest"`
	// MinCandidates is the suggestion threshold override.
	MinCandidates *int `toml:"min_candidates"`
}

// Setup is the [setup] section of the user configuration file. It controls the
// setup wizard's defaults; every field is optional.
type Setup struct {
	// AgentsMD disables the AGENTS.md step when it is false.
	AgentsMD *bool `toml:"agents_md"`
	// Skills disables the agent planning-skill step when it is false.
	Skills *bool `toml:"skills"`
	// MCPScope is the default MCP configuration scope: "user" or "project".
	MCPScope string `toml:"mcp_scope"`
	// Agents holds per-agent overrides keyed by agent identifier.
	Agents map[string]Agent `toml:"agents"`
}

// Agent is an [agents.<id>] section. An explicit enabled=false hides the agent
// from the wizard; enabled=true offers it even when its binary is missing; and
// command overrides the executable used for detection.
type Agent struct {
	Enabled *bool  `toml:"enabled"`
	Command string `toml:"command"`
}

// ConfigPath returns the user configuration file location.
func (p Paths) ConfigPath() string {
	return filepath.Join(p.ConfigDir, "config.toml")
}

// Load reads the user configuration file. A missing file is not an error and
// yields a zero File, so callers apply their own defaults. Unknown keys are
// ignored and malformed TOML is reported with the file path.
func Load(p Paths) (File, error) {
	path := p.ConfigPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return File{}, nil
	}
	if err != nil {
		return File{}, fmt.Errorf("read config %s: %w", path, err)
	}

	var file File
	if err := toml.Unmarshal(data, &file); err != nil {
		return File{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	return file, nil
}

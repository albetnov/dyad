package setup

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/agentinstructions"
)

// instructionsName is the repository instructions file the wizard maintains.
const instructionsName = "AGENTS.md"

const (
	instructionsBegin   = "<!-- dyad:begin -->"
	instructionsHeading = "## Dyad"
)

// instructionsSection is appended to AGENTS.md exactly once.
const instructionsSection = instructionsBegin + "\n" + instructionsHeading + "\n\n" + agentinstructions.V2 + "<!-- dyad:end -->\n"

// instructionsPath is the AGENTS.md location in the project root.
func (s *Service) instructionsPath() string {
	return filepath.Join(s.opts.ProjectRoot, instructionsName)
}

// hasInstructions reports an existing Dyad section, by marker or by a
// hand-written heading.
func hasInstructions(data []byte) bool {
	if bytes.Contains(data, []byte(instructionsBegin)) {
		return true
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == instructionsHeading {
			return true
		}
	}
	return false
}

// appendInstructions returns data followed by the Dyad section, separated by a
// single blank line without disturbing the existing bytes.
func appendInstructions(data []byte) []byte {
	switch {
	case len(data) == 0:
		return []byte(instructionsSection)
	case bytes.HasSuffix(data, []byte("\n\n")):
		return append(append([]byte{}, data...), instructionsSection...)
	case bytes.HasSuffix(data, []byte("\n")):
		out := append(append([]byte{}, data...), '\n')
		return append(out, instructionsSection...)
	default:
		out := append(append([]byte{}, data...), '\n', '\n')
		return append(out, instructionsSection...)
	}
}

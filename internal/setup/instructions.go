package setup

import (
	"bytes"
	"context"
	"fmt"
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
const instructionsSection = instructionsBegin + "\n" + instructionsHeading + "\n\n" + agentinstructions.MCP + "<!-- dyad:end -->\n"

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

// UpdateInstructions replaces the marked Dyad section while preserving all
// surrounding repository instructions.
func (s *Service) UpdateInstructions(context.Context) (Result, error) {
	path := s.instructionsPath()
	result := Result{Kind: KindInstructions, Name: instructionsName, Target: path}
	data, err := s.opts.ReadFile(path)
	if err != nil {
		return Result{}, fmt.Errorf("read %s: %w", path, err)
	}
	begin := []byte(instructionsBegin)
	end := []byte("<!-- dyad:end -->")
	start := bytes.Index(data, begin)
	if start < 0 {
		result.Action = ActionSkipped
		result.Note = "no managed Dyad section found"
		return result, nil
	}
	endAt := bytes.Index(data[start:], end)
	if endAt < 0 {
		return Result{}, fmt.Errorf("update %s: incomplete Dyad section markers", path)
	}
	endAt += start + len(end)
	replacement := []byte(instructionsSection)
	updated := append(append(append([]byte{}, data[:start]...), replacement...), data[endAt:]...)
	if bytes.Equal(data, updated) {
		result.Action = ActionAlready
		return result, nil
	}
	if err := s.opts.WriteFile(path, updated); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", path, err)
	}
	result.Action = ActionConfigured
	return result, nil
}

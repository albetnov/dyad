package setup

import (
	"bytes"
	"path/filepath"
	"strings"
)

// instructionsName is the repository instructions file the wizard maintains.
const instructionsName = "AGENTS.md"

const (
	instructionsBegin   = "<!-- dyad:begin -->"
	instructionsHeading = "## Dyad"
)

// instructionsSection is appended to AGENTS.md exactly once.
const instructionsSection = instructionsBegin + `
` + instructionsHeading + `

This repository is tracked in Dyad, a local MCP task ledger. Before designing or coding:

1. ` + "`search`" + ` for prior decisions and open questions.
2. ` + "`claim_task`" + `, then ` + "`get_task_execution_bundle`" + ` for the task.
3. Plan in three levels: phases ` + "`E1`" + `-` + "`E99`" + `, subtasks ` + "`E1.1`" + `-` + "`E1.99`" + `, steps ` + "`E1.1a`" + `-` + "`E1.1z`" + `; only the active phase has subtasks and later phases are decomposed lazily. Load the ` + "`dyad-planning`" + ` skill when installed for the full playbook, and the ` + "`dyad-migration`" + ` skill when porting existing Markdown docs into the ledger.
4. ` + "`raise_open_question`" + ` when a requirement is ambiguous; set the task ` + "`blocked`" + ` until it is answered.
5. ` + "`raise_decision_request`" + ` for each design choice; accept or reject it with ` + "`update_decision_status`" + `.
6. ` + "`attach_file`" + ` specs, schemas, and visual evidence.
7. ` + "`update_task_status`" + ` with a summary as work moves. Close only when every acceptance criterion is satisfied, naming the decisions, verification run, and deferred scope.
<!-- dyad:end -->
`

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

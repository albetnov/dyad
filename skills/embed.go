// Package skills ships the Agent Skills that dyad setup installs.
//
// Each skill lives in its own directory under this package as SKILL.md, so a
// checkout exposes the playbooks to any skills-aware CLI, and the same files
// are embedded into the binary at build time. The embedded bytes are the only
// source setup installs from: edit the Markdown, not Go.
package skills

import _ "embed"

// Skill is one shipped Agent Skill.
type Skill struct {
	// Name is the directory and frontmatter name.
	Name string
	// Summary is the one-line role shown in the setup selection prompt.
	Summary string
	// Content is the SKILL.md file, written verbatim.
	Content string
}

//go:embed dyad-planning/SKILL.md
var planningSkill string

//go:embed dyad-migration/SKILL.md
var migrationSkill string

// catalog lists the shipped skills in setup report order.
var catalog = []Skill{
	{Name: "dyad-planning", Summary: "plan and decompose work", Content: planningSkill},
	{Name: "dyad-migration", Summary: "bring existing docs into the ledger", Content: migrationSkill},
}

// All returns the shipped skills in catalog order.
func All() []Skill {
	all := make([]Skill, len(catalog))
	copy(all, catalog)
	return all
}

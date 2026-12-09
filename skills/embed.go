// Package skills provides the project-installable Dyad Agent Skill files.
package skills

import "embed"

// Files contains the skill sources and their agent metadata as shipped by Dyad.
//
//go:embed dyad-planning/SKILL.md dyad-planning/agents/openai.yaml dyad-migration/SKILL.md dyad-migration/agents/openai.yaml
var Files embed.FS

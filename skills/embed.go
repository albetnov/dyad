// Package skills provides the project-installable Dyad Agent Skill files.
package skills

import "embed"

// Files contains the complete Dyad skill shipped by Dyad.
//
//go:embed dyad
var Files embed.FS

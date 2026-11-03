package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/skills"
)

// skillDir resolves the skill directory for a layout and scope.
func (s *Service) skillDir(layout skillLayout, scope Scope) (string, error) {
	switch layout {
	case skillUniversal:
		if scope == ScopeUser {
			return s.homeFile(".agents", "skills")
		}
		return s.projectFile(".agents", "skills"), nil
	case skillClaude:
		if scope == ScopeUser {
			return s.homeFile(".claude", "skills")
		}
		return s.projectFile(".claude", "skills"), nil
	default:
		return "", fmt.Errorf("%w: unknown skill layout %q", core.ErrInvalidInput, layout)
	}
}

// skillLabel names a layout in the setup report.
func skillLabel(layout skillLayout) string {
	if layout == skillClaude {
		return "claude skill"
	}
	return "agent skill"
}

// Skills returns the shipped Agent Skills in report order. The playbooks live in
// the repository skills directory and are embedded at build time.
func Skills() []skills.Skill {
	return skills.All()
}

// SkillNames returns the shipped skill names in report order.
func SkillNames() []string {
	shipped := skills.All()
	names := make([]string, 0, len(shipped))
	for _, skill := range shipped {
		names = append(names, skill.Name)
	}
	return names
}

// ParseSkillNames validates requested skill names and returns them in catalog
// order without duplicates. An empty request is an error: skipping the step is
// the caller's switch, never an empty selection.
func ParseSkillNames(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("%w: no skill names given", core.ErrInvalidInput)
	}

	wanted := make(map[string]bool, len(values))
	for _, value := range values {
		wanted[strings.TrimSpace(value)] = true
	}

	names := make([]string, 0, len(wanted))
	for _, name := range SkillNames() {
		if wanted[name] {
			names = append(names, name)
			delete(wanted, name)
		}
	}
	if len(wanted) > 0 {
		unknown := make([]string, 0, len(wanted))
		for name := range wanted {
			unknown = append(unknown, strconv.Quote(name))
		}
		sort.Strings(unknown)
		return nil, fmt.Errorf("%w: unknown skill %s; known skills: %s",
			core.ErrInvalidInput, strings.Join(unknown, ", "), strings.Join(SkillNames(), ", "))
	}
	return names, nil
}

// ConfigureSkills installs the selected skills once for each distinct layout
// the selected agents need, in input order, and reports one result per file. An
// empty selection installs every skill; a name outside the catalog is reported
// as a failure. A failure is reported for that file and never aborts the rest.
func (s *Service) ConfigureSkills(_ context.Context, scope Scope, ids []AgentID, selection []string) []Result {
	shipped, unknown := selectedSkills(selection)
	results := make([]Result, 0, len(ids)*len(shipped)+len(unknown))
	for _, name := range unknown {
		results = append(results, Result{
			Kind:   KindSkill,
			Name:   name + " skill",
			Action: ActionFailed,
			Err:    fmt.Errorf("%w: unknown skill %q", core.ErrInvalidInput, name),
		})
	}
	seen := make(map[skillLayout]bool, len(ids))
	for _, id := range ids {
		spec, known := specByID(id)
		if !known {
			results = append(results, Result{
				Kind:   KindSkill,
				Agent:  id,
				Name:   string(id) + " skill",
				Action: ActionFailed,
				Err:    fmt.Errorf("%w: unknown agent %q", core.ErrInvalidInput, id),
			})
			continue
		}
		if seen[spec.skills] {
			continue
		}
		seen[spec.skills] = true
		results = append(results, s.configureLayout(scope, spec.skills, shipped)...)
	}
	return results
}

// selectedSkills keeps the catalog entries named by selection in catalog order.
// An empty selection means every skill; names outside the catalog are returned
// separately so the caller can report them.
func selectedSkills(selection []string) ([]skills.Skill, []string) {
	shipped := skills.All()
	if len(selection) == 0 {
		return shipped, nil
	}

	wanted := make(map[string]bool, len(selection))
	for _, name := range selection {
		wanted[name] = true
	}
	selected := make([]skills.Skill, 0, len(shipped))
	for _, skill := range shipped {
		if wanted[skill.Name] {
			selected = append(selected, skill)
			delete(wanted, skill.Name)
		}
	}

	unknown := make([]string, 0, len(wanted))
	for name := range wanted {
		unknown = append(unknown, name)
	}
	sort.Strings(unknown)
	return selected, unknown
}

// configureLayout resolves one skill directory and installs every selected
// skill into it. A directory failure is one result; otherwise each file reports
// independently.
func (s *Service) configureLayout(scope Scope, layout skillLayout, shipped []skills.Skill) []Result {
	directory, err := s.skillDir(layout, scope)
	if err != nil {
		return []Result{{
			Kind:   KindSkill,
			Name:   skillLabel(layout),
			Action: ActionFailed,
			Err:    err,
		}}
	}
	results := make([]Result, 0, len(shipped))
	for _, skill := range shipped {
		results = append(results, s.configureSkill(directory, skill))
	}
	return results
}

func (s *Service) configureSkill(directory string, skill skills.Skill) Result {
	result := Result{Kind: KindSkill, Name: skill.Name + " skill"}
	path := filepath.Join(directory, skill.Name, "SKILL.md")
	result.Target = path

	existing, readErr := s.opts.ReadFile(path)
	switch {
	case readErr == nil && bytes.Equal(existing, []byte(skill.Content)):
		result.Action = ActionAlready
		return result
	case readErr != nil && !errors.Is(readErr, fs.ErrNotExist):
		result.Action = ActionFailed
		result.Err = fmt.Errorf("read %s: %w", path, readErr)
		return result
	}

	if err := s.opts.WriteFile(path, []byte(skill.Content)); err != nil {
		result.Action = ActionFailed
		result.Err = fmt.Errorf("write %s: %w", path, err)
		return result
	}
	result.Action = ActionConfigured
	return result
}

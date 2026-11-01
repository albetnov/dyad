package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/albetnov/dyad/internal/core"
)

// planningSkillName is the directory name and frontmatter name of the skill
// setup installs for agent CLIs.
const planningSkillName = "dyad-planning"

// planningSkillDescription is the routing description agents match against.
const planningSkillDescription = "Plan, break down, or execute Dyad work as phases, subtasks, and steps. Use when creating or reorganizing Dyad tasks, numbering epics (E1-E99), or deciding how deep to decompose a phase."

// planningSkill is written verbatim as SKILL.md. The hierarchy is opinionated
// on purpose: phases are E1-E99, subtasks E1.1-E1.99, steps E1.1a-E1.1z, and
// only the active phase carries subtasks.
const planningSkill = `---
name: ` + planningSkillName + `
description: ` + planningSkillDescription + `
---

# Dyad planning

Dyad is the plan. Shape it in three levels and decompose it in the direction the work moves.

## The hierarchy

| Level   | Title prefix  | Parent  | Range                 |
| ------- | ------------- | ------- | --------------------- |
| Phase   | ` + "`E1 — ...`" + `    | none    | ` + "`E1`-`E99`" + `         |
| Subtask | ` + "`E1.1 — ...`" + `  | phase   | ` + "`E1.1`-`E1.99`" + `     |
| Step    | ` + "`E1.1a — ...`" + ` | subtask | ` + "`E1.1a`-`E1.1z`" + `    |

Create each phase as a root task, its subtasks as children, and its steps as
children of a subtask. Three levels is the whole ladder: a step is where
decomposition stops. A title carries its number, so ` + "`E1.1a`" + ` names its
phase and subtask without reading the tree.

## One active phase

Only the active phase has subtasks. Every other phase stays a single root task
with no children. Break down the next phase only when it becomes active.

Filling an empty ledger: create the phases you can name, numbered from ` + "`E1`" + `,
and break down only ` + "`E1`" + ` to depth 2. Leave later phases as single tasks and
create no ` + "`E1.x.y`" + ` steps yet.

## Decompose lazily

The plan follows the phase, not the other way around. Accepted decisions and
discovered work routinely invalidate detail planned too early.

1. When a phase becomes active, create or revise its ` + "`E1.x`" + ` subtasks. Create
   only what the phase can finish.
2. When a subtask starts, create its ` + "`E1.x.y`" + ` steps. Steps are disposable:
   rewrite them when a decision changes the path.
3. When a subtask finishes, update the phase description with what shipped,
   what remains, and the verification run.
4. When a phase finishes, record its outcome and break down the next phase.

Lazy means late, not vague: every created task still carries a concrete title,
description, path scopes, and acceptance criteria.

## Use the ledger

1. ` + "`search`" + ` for prior decisions and open questions before planning.
2. ` + "`claim_task`" + ` the phase, then load ` + "`get_task_execution_bundle`" + `.
3. Turn an ambiguity into ` + "`raise_open_question`" + `; move the task to ` + "`blocked`" + `
   until it is answered.
4. Turn each design choice or deferral into ` + "`raise_decision_request`" + `, then
   accept or reject it.
5. Move status with ` + "`update_task_status`" + ` and a summary that names the phase.

## Done

The plan is correct when:

- every task's prefix matches its parent chain (` + "`E1.1a`" + ` sits under ` + "`E1.1`" + `,
  which sits under ` + "`E1`" + `);
- no phase other than the active one has children;
- no task has a fourth-level child;
- every started subtask has the steps it needs, and no future phase has any;
- every acceptance criterion is satisfied by work, not by a plan entry.
`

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

// ConfigureSkills installs the planning skill once for each distinct layout the
// selected agents need, in input order. A failure is reported for that layout
// and never aborts the rest.
func (s *Service) ConfigureSkills(_ context.Context, scope Scope, ids []AgentID) []Result {
	results := make([]Result, 0, len(ids))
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
		results = append(results, s.configureSkill(scope, spec.skills))
	}
	return results
}

func (s *Service) configureSkill(scope Scope, layout skillLayout) Result {
	result := Result{Kind: KindSkill, Name: skillLabel(layout)}
	directory, err := s.skillDir(layout, scope)
	if err != nil {
		result.Action = ActionFailed
		result.Err = err
		return result
	}

	path := filepath.Join(directory, planningSkillName, "SKILL.md")
	result.Target = path

	existing, readErr := s.opts.ReadFile(path)
	switch {
	case readErr == nil && bytes.Equal(existing, []byte(planningSkill)):
		result.Action = ActionAlready
		return result
	case readErr != nil && !errors.Is(readErr, fs.ErrNotExist):
		result.Action = ActionFailed
		result.Err = fmt.Errorf("read %s: %w", path, readErr)
		return result
	}

	if err := s.opts.WriteFile(path, []byte(planningSkill)); err != nil {
		result.Action = ActionFailed
		result.Err = fmt.Errorf("write %s: %w", path, err)
		return result
	}
	result.Action = ActionConfigured
	return result
}

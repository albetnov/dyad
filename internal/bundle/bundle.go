// Package bundle assembles task execution context from linked features.
package bundle

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

// TaskBundler loads a task with its parent and direct children.
type TaskBundler interface {
	Bundle(ctx context.Context, id core.TaskID) (task.ExecutionBundle, error)
}

// DecisionMatcher returns accepted decisions relevant to path scopes.
type DecisionMatcher interface {
	Matching(ctx context.Context, projectID core.ProjectID, taskPathScopes []string) ([]decision.Decision, error)
}

// QuestionMatcher returns open questions relevant to a task and path scopes.
type QuestionMatcher interface {
	Matching(ctx context.Context, projectID core.ProjectID, taskID core.TaskID, taskPathScopes []string) ([]question.Question, error)
}

// Bundle is the prompt-ready context for a task plus linked records.
type Bundle struct {
	Task      task.Task
	Parent    *task.Task
	Children  []task.Task
	Decisions []decision.Decision
	Questions []question.Question
}

// Build loads the task bundle and enriches it with matching decisions and
// questions.
func Build(ctx context.Context, id core.TaskID, tasks TaskBundler, decisions DecisionMatcher, questions QuestionMatcher) (Bundle, error) {
	base, err := tasks.Bundle(ctx, id)
	if err != nil {
		return Bundle{}, err
	}

	matchedDecisions, err := decisions.Matching(ctx, base.Task.ProjectID, base.Task.PathScopes)
	if err != nil {
		return Bundle{}, fmt.Errorf("match decisions: %w", err)
	}

	matchedQuestions, err := questions.Matching(ctx, base.Task.ProjectID, base.Task.ID, base.Task.PathScopes)
	if err != nil {
		return Bundle{}, fmt.Errorf("match questions: %w", err)
	}

	slices.SortFunc(matchedDecisions, func(a, b decision.Decision) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(matchedQuestions, func(a, b question.Question) int { return cmp.Compare(a.ID, b.ID) })

	return Bundle{
		Task:      base.Task,
		Parent:    base.Parent,
		Children:  base.Children,
		Decisions: matchedDecisions,
		Questions: matchedQuestions,
	}, nil
}

// Markdown renders the task bundle followed by linked decisions and questions.
func (b Bundle) Markdown() string {
	var builder strings.Builder
	builder.WriteString(task.ExecutionBundle{
		Task:     b.Task,
		Parent:   b.Parent,
		Children: b.Children,
	}.Markdown())

	builder.WriteString("\n\n## Linked decisions\n\n")
	if len(b.Decisions) == 0 {
		builder.WriteString("_None._\n\n")
	} else {
		for _, d := range b.Decisions {
			fmt.Fprintf(&builder, "### %s — %s\n\n", d.ID, d.Title)
			if len(d.PathScopes) > 0 {
				fmt.Fprintf(&builder, "- Path scopes: %s\n", strings.Join(d.PathScopes, ", "))
			}
			fmt.Fprintf(&builder, "- Decision: %s\n", d.Decision)
			if d.Consequences != "" {
				fmt.Fprintf(&builder, "- Consequences: %s\n", d.Consequences)
			}
			builder.WriteString("\n")
		}
	}

	builder.WriteString("## Open questions\n\n")
	if len(b.Questions) == 0 {
		builder.WriteString("_None._\n\n")
	} else {
		for _, q := range b.Questions {
			fmt.Fprintf(&builder, "### %s — %s (%s)\n\n", q.ID, q.Question, q.Priority)
			if q.TaskID != nil {
				fmt.Fprintf(&builder, "- Task: %s\n", q.TaskID)
			}
			if len(q.PathScopes) > 0 {
				fmt.Fprintf(&builder, "- Path scopes: %s\n", strings.Join(q.PathScopes, ", "))
			}
			if q.Context != "" {
				fmt.Fprintf(&builder, "- Context: %s\n", q.Context)
			}
			builder.WriteString("\n")
		}
	}

	return strings.TrimRight(builder.String(), "\n")
}

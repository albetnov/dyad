// Package bundle assembles task execution context from linked features.
package bundle

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/albetnov/dyad/internal/attachment"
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

// QuestionMatcher returns open questions relevant to a task, its release, and
// path scopes.
type QuestionMatcher interface {
	Matching(ctx context.Context, projectID core.ProjectID, taskID core.TaskID, taskPathScopes []string, releaseID *core.ReleaseID) ([]question.Question, error)
}

// AttachmentLister returns the task's stored attachments.
type AttachmentLister interface {
	List(ctx context.Context, input attachment.ListInput) ([]attachment.Attachment, error)
}

// Bundle is the prompt-ready context for a task plus linked records.
type Bundle struct {
	Task        task.Task
	Parent      *task.Task
	Children    []task.Task
	Decisions   []decision.Decision
	Questions   []question.Question
	Attachments []attachment.Attachment
}

// Build loads the task bundle and enriches it with matching decisions and
// questions.
func Build(ctx context.Context, id core.TaskID, tasks TaskBundler, decisions DecisionMatcher, questions QuestionMatcher, attachments AttachmentLister) (Bundle, error) {
	base, err := tasks.Bundle(ctx, id)
	if err != nil {
		return Bundle{}, err
	}

	matchedDecisions, err := decisions.Matching(ctx, base.Task.ProjectID, base.Task.PathScopes)
	if err != nil {
		return Bundle{}, fmt.Errorf("match decisions: %w", err)
	}

	matchedQuestions, err := questions.Matching(ctx, base.Task.ProjectID, base.Task.ID, base.Task.PathScopes, base.Task.ReleaseID)
	if err != nil {
		return Bundle{}, fmt.Errorf("match questions: %w", err)
	}

	matchedAttachments, err := attachments.List(ctx, attachment.ListInput{
		ProjectID: base.Task.ProjectID,
		TaskID:    &base.Task.ID,
	})
	if err != nil {
		return Bundle{}, fmt.Errorf("list attachments: %w", err)
	}

	slices.SortFunc(matchedDecisions, func(a, b decision.Decision) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(matchedQuestions, func(a, b question.Question) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(matchedAttachments, func(a, b attachment.Attachment) int { return cmp.Compare(a.ID, b.ID) })

	return Bundle{
		Task:        base.Task,
		Parent:      base.Parent,
		Children:    base.Children,
		Decisions:   matchedDecisions,
		Questions:   matchedQuestions,
		Attachments: matchedAttachments,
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
			fmt.Fprintf(&builder, "### %s — %s\n\n", d.Number, d.Title)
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
			fmt.Fprintf(&builder, "### %s — %s (%s)\n\n", q.Number, q.Question, q.Priority)
			wroteDetail := false
			if q.TaskNumber != nil {
				fmt.Fprintf(&builder, "- Task: %s\n", q.TaskNumber)
				wroteDetail = true
			}
			if q.ReleaseNumber != nil {
				fmt.Fprintf(&builder, "- Release: %s\n", q.ReleaseNumber)
				wroteDetail = true
			}
			if len(q.PathScopes) > 0 {
				fmt.Fprintf(&builder, "- Path scopes: %s\n", strings.Join(q.PathScopes, ", "))
				wroteDetail = true
			}
			if q.Context != "" {
				fmt.Fprintf(&builder, "- Context: %s\n", q.Context)
				wroteDetail = true
			}
			if wroteDetail {
				builder.WriteString("\n")
			}
		}
	}

	builder.WriteString("## Attachments\n\n")
	if len(b.Attachments) == 0 {
		builder.WriteString("_None._\n\n")
	} else {
		for _, item := range b.Attachments {
			fmt.Fprintf(&builder, "### %s — %s\n\n", item.ID, item.Filename)
			fmt.Fprintf(&builder, "- URI: %s\n", item.URI())
			fmt.Fprintf(&builder, "- Media type: %s\n", item.MediaType)
			if item.Caption != "" {
				fmt.Fprintf(&builder, "- Caption: %s\n", item.Caption)
			}
			builder.WriteString("\n")
		}
	}

	return strings.TrimRight(builder.String(), "\n")
}

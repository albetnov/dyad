package task

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/albetnov/dyad/internal/decision"
)

// RelatedDecision preserves the explicit reference and its effective successor.
type RelatedDecision struct {
	Referenced decision.Decision
	Effective  decision.Decision
}

// ExecutionBundle is the prompt-ready context for a task.
type ExecutionBundle struct {
	Task             Task
	Parent           *Task
	Children         []Task
	RelatedDecisions []RelatedDecision
}

// Markdown renders the bundle in a deterministic, prompt-ready form.
func (b ExecutionBundle) Markdown() string {
	var builder strings.Builder

	fmt.Fprintf(&builder, "# %s — %s\n\n", b.Task.Number, b.Task.Title)
	fmt.Fprintf(&builder, "- Status: %s\n", b.Task.Status)
	fmt.Fprintf(&builder, "- Project: %s\n", b.Task.ProjectID)
	if b.Parent != nil {
		fmt.Fprintf(&builder, "- Parent: %s — %s (%s)\n", b.Parent.Number, b.Parent.Title, b.Parent.Status)
	}
	if b.Task.ReleaseNumber != nil {
		fmt.Fprintf(&builder, "- Release: %s\n", b.Task.ReleaseNumber)
	}
	if claim := claimSummary(b.Task); claim != "" {
		fmt.Fprintf(&builder, "- Claimed by: %s\n", claim)
	}
	if b.Task.LastSummary != "" {
		fmt.Fprintf(&builder, "- Last summary: %s\n", b.Task.LastSummary)
	}
	if b.Task.CompletionRatio != nil {
		fmt.Fprintf(&builder, "- Completion ratio: %s\n", formatRatio(*b.Task.CompletionRatio))
	}
	if b.Task.PartialReasonDecisionNumber != nil {
		fmt.Fprintf(&builder, "- Partial reason: %s\n", b.Task.PartialReasonDecisionNumber)
	}

	builder.WriteString("\n## Description\n\n")
	if b.Task.Description == "" {
		builder.WriteString("_None._\n")
	} else {
		builder.WriteString(b.Task.Description)
		builder.WriteString("\n")
	}

	builder.WriteString("\n## Path scopes\n\n")
	writeStringList(&builder, b.Task.PathScopes)

	builder.WriteString("\n## Acceptance criteria\n\n")
	if len(b.Task.AcceptanceCriteria) == 0 {
		builder.WriteString("_None._\n")
	} else {
		for _, criterion := range b.Task.AcceptanceCriteria {
			mark := " "
			if criterion.Satisfied {
				mark = "x"
			}
			fmt.Fprintf(&builder, "- [%s] %s\n", mark, criterion.Text)
		}
	}

	builder.WriteString("\n## Child tasks\n\n")
	if len(b.Children) == 0 {
		builder.WriteString("_None._\n")
	} else {
		for _, child := range b.Children {
			fmt.Fprintf(&builder, "- %s — %s (%s)\n", child.Number, child.Title, child.Status)
		}
	}

	return strings.TrimRight(builder.String(), "\n")
}

func writeStringList(builder *strings.Builder, values []string) {
	if len(values) == 0 {
		builder.WriteString("_None._\n")
		return
	}
	for _, value := range values {
		fmt.Fprintf(builder, "- %s\n", value)
	}
}

func claimSummary(t Task) string {
	if t.ClaimedBy == nil && t.ClaimedAt == nil {
		return ""
	}

	label := "unknown"
	if t.ClaimedBy != nil && strings.TrimSpace(*t.ClaimedBy) != "" {
		label = *t.ClaimedBy
	}

	details := make([]string, 0, 2)
	if t.ClaimedByHarness != nil && strings.TrimSpace(*t.ClaimedByHarness) != "" {
		details = append(details, *t.ClaimedByHarness)
	}
	if t.ClaimedByModel != nil && strings.TrimSpace(*t.ClaimedByModel) != "" {
		details = append(details, *t.ClaimedByModel)
	}
	if len(details) > 0 {
		label += " (" + strings.Join(details, ", ") + ")"
	}
	return label + " [self-reported]"
}

func formatRatio(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

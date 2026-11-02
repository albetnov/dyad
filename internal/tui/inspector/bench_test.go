package inspector

import (
	"fmt"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

func BenchmarkContentScroll(b *testing.B) {
	selected := task.Task{
		ID: core.TaskID(7), ProjectID: 1, Number: 7, Title: "Auth",
		Description: "## Context\n\nRotate **refresh** tokens.\n\n- Keep callbacks stable\n- Rotate on every request\n",
		Status:      task.StatusInProgress,
	}
	for i := range 40 {
		selected.PathScopes = append(selected.PathScopes, fmt.Sprintf("src/auth/scope-%d/**", i))
		selected.AcceptanceCriteria = append(selected.AcceptanceCriteria, task.AcceptanceCriterion{
			Text: fmt.Sprintf("Criterion %d holds under load", i), Satisfied: i%2 == 0,
		})
	}
	child := task.Task{ID: 9, Number: 9, Title: "Child"}
	detail := bundle.Bundle{Task: selected, Parent: &child}
	for i := range 10 {
		detail.Decisions = append(detail.Decisions, decision.Decision{Number: core.DecisionNumber(i + 1), Title: "ADR"})
		detail.Questions = append(detail.Questions, question.Question{Number: core.QuestionNumber(i + 1), Question: "Ask?"})
		detail.Attachments = append(detail.Attachments, attachment.Attachment{ID: core.AttachmentID(i + 1), Filename: "file.md"})
	}
	m := New(theme.New(false, false), keys.Default(), true, func() time.Time { return time.Unix(0, 0) })
	m.SetLoaded(true)
	m.Select(selected, true)
	m.SetDetail(detail, nil)
	m.SetGeometry(80, 30)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Scroll(1)
		m.Tick()
		_ = m.Content()
		_ = m.MaxOffset()
	}
}

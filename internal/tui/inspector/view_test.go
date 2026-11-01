package inspector

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

func TestDocumentRendersDescriptionMarkdown(t *testing.T) {
	m := New(theme.New(false, false), keys.Default(), false, nil)
	m.SetLoaded(true)

	selected := task.Task{
		ID:          core.TaskID(7),
		ProjectID:   core.ProjectID(1),
		Title:       "Auth",
		Description: "## Context\n\nRotate **refresh** tokens.\n\n- Keep callbacks stable",
		PathScopes:  []string{"src/auth/**"},
		Status:      task.StatusInProgress,
	}
	m.Select(selected, true)
	m.SetDetail(bundle.Bundle{Task: selected}, nil)
	m.SetGeometry(80, 40)

	content := ansi.Strip(strings.Join(m.Content(), "\n"))
	for _, want := range []string{"DESCRIPTION", "## Context", "Rotate", "refresh", "Keep callbacks stable", "PATH SCOPES"} {
		if !strings.Contains(content, want) {
			t.Fatalf("Content() missing %q:\n%s", want, content)
		}
	}
	if strings.Contains(content, "**refresh**") {
		t.Fatalf("Content() kept raw strong markers:\n%s", content)
	}
	if strings.Index(content, "DESCRIPTION") > strings.Index(content, "PATH SCOPES") {
		t.Fatalf("DESCRIPTION is not before PATH SCOPES:\n%s", content)
	}
}

func TestDocumentOmitsEmptyDescription(t *testing.T) {
	m := New(theme.New(false, false), keys.Default(), false, nil)
	m.SetLoaded(true)

	selected := task.Task{ID: core.TaskID(7), ProjectID: core.ProjectID(1), Title: "Auth", Status: task.StatusInProgress}
	m.Select(selected, true)
	m.SetDetail(bundle.Bundle{Task: selected}, nil)
	m.SetGeometry(80, 20)

	if content := strings.Join(m.Content(), "\n"); strings.Contains(content, "DESCRIPTION") {
		t.Fatalf("Content() unexpectedly lists a description:\n%s", content)
	}
}

func TestDescriptionCacheTracksWidth(t *testing.T) {
	m := New(theme.New(false, false), keys.Default(), false, nil)
	m.SetLoaded(true)

	selected := task.Task{
		ID:          core.TaskID(7),
		ProjectID:   core.ProjectID(1),
		Title:       "Auth",
		Description: "A description long enough to wrap differently at each width.",
		Status:      task.StatusInProgress,
	}
	m.Select(selected, true)
	m.SetDetail(bundle.Bundle{Task: selected}, nil)

	m.SetGeometry(20, 20)
	narrow := len(m.desc.lines)
	m.SetGeometry(60, 20)
	wide := len(m.desc.lines)
	if m.desc.width != 60 || wide >= narrow {
		t.Fatalf("cache width = %d, narrow lines = %d, wide lines = %d", m.desc.width, narrow, wide)
	}
}

func TestDocumentRendersAttachments(t *testing.T) {
	m := New(theme.New(false, false), keys.Default(), false, func() time.Time {
		return time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	})
	m.SetLoaded(true)

	selected := task.Task{
		ID:        core.TaskID(7),
		ProjectID: core.ProjectID(1),
		Title:     "Auth",
		Status:    task.StatusInProgress,
		CreatedAt: time.Date(2026, 10, 30, 11, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 10, 30, 11, 30, 0, 0, time.UTC),
	}
	m.Select(selected, true)
	m.SetDetail(bundle.Bundle{
		Task: selected,
		Attachments: []attachment.Attachment{
			{
				ID:        core.AttachmentID(2),
				ProjectID: core.ProjectID(1),
				TaskID:    ptrTaskID(7),
				Filename:  "spec.md",
				MediaType: "text/markdown",
			},
			{
				ID:        core.AttachmentID(1),
				ProjectID: core.ProjectID(1),
				TaskID:    ptrTaskID(7),
				Filename:  "mock.png",
				MediaType: "image/png",
				Caption:   "Dashboard mock",
			},
		},
	}, nil)
	m.SetGeometry(80, 40)

	content := strings.Join(m.Content(), "\n")
	for _, want := range []string{"ATTACHMENTS", "ATT-1  mock.png  image/png", "Dashboard mock", "ATT-2  spec.md  text/markdown"} {
		if !strings.Contains(content, want) {
			t.Fatalf("Content() missing %q:\n%s", want, content)
		}
	}
}

func TestDocumentMarksStaleClaim(t *testing.T) {
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	m := New(theme.New(false, false), keys.Default(), false, func() time.Time { return now })
	m.SetLoaded(true)

	claimedAt := now.Add(-25 * time.Hour)
	selected := task.Task{
		ID:        core.TaskID(7),
		ProjectID: core.ProjectID(1),
		Title:     "Abandoned",
		Status:    task.StatusInProgress,
		ClaimedBy: new("agent-a"),
		ClaimedAt: &claimedAt,
		CreatedAt: claimedAt,
		UpdatedAt: claimedAt,
	}
	m.Select(selected, true)
	m.SetDetail(bundle.Bundle{Task: selected}, nil)
	m.SetGeometry(80, 20)

	if content := strings.Join(m.Content(), "\n"); !strings.Contains(content, "STALE CLAIM") {
		t.Fatalf("Content() is missing the stale claim badge:\n%s", content)
	}
}

func TestDocumentOmitsAttachmentsWhenEmpty(t *testing.T) {
	m := New(theme.New(false, false), keys.Default(), false, nil)
	m.SetLoaded(true)

	selected := task.Task{
		ID:        core.TaskID(7),
		ProjectID: core.ProjectID(1),
		Title:     "Auth",
		Status:    task.StatusInProgress,
	}
	m.Select(selected, true)
	m.SetDetail(bundle.Bundle{Task: selected}, nil)
	m.SetGeometry(80, 20)

	if content := strings.Join(m.Content(), "\n"); strings.Contains(content, "ATTACHMENTS") {
		t.Fatalf("Content() unexpectedly lists attachments:\n%s", content)
	}
}

func ptrTaskID(id core.TaskID) *core.TaskID { return &id }

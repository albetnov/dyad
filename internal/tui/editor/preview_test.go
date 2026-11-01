package editor

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

func previewModel(t *testing.T, width, height int) Model {
	t.Helper()
	m := New(context.Background(), nil, task.AgentInfo{}, theme.New(false, false), keys.Default())
	m.OpenNew()
	m.SetGeometry(width, height)
	m.focus = DescriptionField
	return m
}

func TestDescriptionViewportIsTallerThanCriteria(t *testing.T) {
	for _, height := range []int{8, 12, 15, 19, 24, 30} {
		desc, criteria := descRowsFor(height), textareaRowsFor(height)
		if height >= 18 && desc <= criteria {
			t.Fatalf("height %d: DESC rows = %d, CRITERIA rows = %d, want DESC taller",
				height, desc, criteria)
		}
		if desc < criteria {
			t.Fatalf("height %d: DESC rows = %d, CRITERIA rows = %d, want DESC at least as tall",
				height, desc, criteria)
		}
	}
}

func TestPreviewRendersMarkdownAndScrolls(t *testing.T) {
	m := previewModel(t, 60, 5)
	value := "# Plan\n\n- one\n- **two**\n\n```go\nfmt.Println(\"hi\")\n```"
	m.fields[DescriptionField].value = value
	m.fields[DescriptionField].cursor = len([]rune(value))

	m.togglePreview()
	if !m.Previewing() || m.TextareaFocused() {
		t.Fatalf("previewing = %v, textarea = %v", m.Previewing(), m.TextareaFocused())
	}
	if got := m.ModalContentRows(20); got != 6 {
		t.Fatalf("preview content rows = %d, want the content-sized card", got)
	}
	raw := strings.Join(m.Content(), "\n")
	if strings.Contains(raw, "\x1b[38") || strings.Contains(raw, "\x1b[48") {
		t.Fatalf("NO_COLOR preview emitted colour:\n%q", raw)
	}
	frame := ansi.Strip(raw)
	for _, want := range []string{"# Plan", "two"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("preview is missing %q:\n%s", want, frame)
		}
	}

	m.previewScroll = 0
	m.Update(specialKey(tea.KeyDown))
	if m.previewScroll != 1 {
		t.Fatalf("down scrolled to %d, want 1", m.previewScroll)
	}
	m.Update(specialKey(tea.KeyEnd))
	if m.previewScroll != m.previewMaxScroll() {
		t.Fatalf("end scrolled to %d, want %d", m.previewScroll, m.previewMaxScroll())
	}
	if frame := strings.Join(m.Content(), "\n"); !strings.Contains(frame, "fmt.Println") {
		t.Fatalf("scrolled preview is missing the code block:\n%s", frame)
	}
	m.Update(specialKey(tea.KeyHome))
	if m.previewScroll != 0 {
		t.Fatalf("home scrolled to %d, want 0", m.previewScroll)
	}
}

func TestPreviewKeepsDraftAndIgnoresTyping(t *testing.T) {
	m := previewModel(t, 80, 24)
	m.fields[DescriptionField].value = "keep me"
	m.fields[DescriptionField].cursor = 3
	before := m.fields[DescriptionField]

	m.Update(ctrlKey('p'))
	if !m.Previewing() {
		t.Fatal("Ctrl+P did not open the preview")
	}
	m.Update(keyPress('x'))
	if got := m.fields[DescriptionField]; got.value != before.value || got.cursor != before.cursor {
		t.Fatalf("typing in preview changed the draft: %+v", got)
	}

	m.Update(ctrlKey('p'))
	if m.Previewing() {
		t.Fatal("Ctrl+P did not return to the form")
	}
	if got := m.fields[DescriptionField]; got.value != "keep me" || got.cursor != 3 {
		t.Fatalf("returned draft = %+v, want value and caret intact", got)
	}
}

func TestPreviewEmptyState(t *testing.T) {
	m := previewModel(t, 80, 24)
	m.togglePreview()
	frame := strings.Join(m.Content(), "\n")
	if !strings.Contains(frame, "nothing to preview yet") {
		t.Fatalf("empty preview = %q", frame)
	}
}

func TestPreviewValidationErrorReturnsToForm(t *testing.T) {
	m := previewModel(t, 80, 24)
	m.backend = previewBackend{}
	m.fields[ParentField].value = "not-a-task"
	m.togglePreview()
	m.Update(ctrlKey('s'))
	if m.Previewing() {
		t.Fatal("validation error stayed behind the preview")
	}
	if m.Error() == "" {
		t.Fatal("validation error was not recorded")
	}
}

type previewBackend struct{}

func (previewBackend) AddTask(context.Context, task.AddInput) (task.Task, error) {
	return task.Task{}, nil
}

func (previewBackend) UpdateTaskInfo(context.Context, task.UpdateInfoInput) (task.Task, error) {
	return task.Task{}, nil
}

func (previewBackend) UpdateTaskStatus(context.Context, task.UpdateStatusInput) (task.Task, error) {
	return task.Task{}, nil
}

func (previewBackend) DeleteTask(context.Context, core.TaskID) error {
	return nil
}

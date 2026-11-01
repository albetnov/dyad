package editor

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

type deleteBackend struct {
	deleted []core.TaskID
	err     error
}

func (b *deleteBackend) AddTask(context.Context, task.AddInput) (task.Task, error) {
	return task.Task{}, nil
}

func (b *deleteBackend) UpdateTaskInfo(context.Context, task.UpdateInfoInput) (task.Task, error) {
	return task.Task{}, nil
}

func (b *deleteBackend) UpdateTaskStatus(context.Context, task.UpdateStatusInput) (task.Task, error) {
	return task.Task{}, nil
}

func (b *deleteBackend) DeleteTask(_ context.Context, id core.TaskID) error {
	b.deleted = append(b.deleted, id)
	return b.err
}

func deleteModel(t *testing.T, backend Backend, children int) Model {
	t.Helper()
	m := New(context.Background(), backend, task.AgentInfo{}, theme.New(false, false), keys.Default())
	m.SetGeometry(40, 10)
	m.OpenDelete(task.Task{ID: 7, Title: "Auth"}, children)
	return m
}

func TestDeleteArmsThenDeletes(t *testing.T) {
	backend := &deleteBackend{}
	m := deleteModel(t, backend, 0)
	if m.Title() != "DELETE TSK-7" || m.DeleteBlocked() {
		t.Fatalf("title = %q blocked = %v", m.Title(), m.DeleteBlocked())
	}
	if frame := strings.Join(m.Content(), "\n"); !strings.Contains(frame, "permanently removes") {
		t.Fatalf("delete card is missing the warning:\n%s", frame)
	}

	if cmd := m.Update(specialKey(tea.KeyEnter)); cmd != nil {
		t.Fatal("first Enter returned a command, want an armed confirmation")
	}
	if !m.Confirming() {
		t.Fatal("first Enter did not arm the deletion")
	}
	if frame := strings.Join(m.Content(), "\n"); !strings.Contains(frame, "press enter again") {
		t.Fatalf("armed card is missing the confirmation:\n%s", frame)
	}

	cmd := m.Update(specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("second Enter did not return the delete command")
	}
	msg, ok := cmd().(DeletedMsg)
	if !ok || msg.ID != 7 || msg.Err != nil {
		t.Fatalf("delete message = %#v", msg)
	}
	if len(backend.deleted) != 1 || backend.deleted[0] != 7 {
		t.Fatalf("deleted = %v", backend.deleted)
	}
	if !m.ApplyDeleted(msg) || m.Open() {
		t.Fatal("successful deletion left the card open")
	}
}

func TestDeleteBlockedByChildren(t *testing.T) {
	m := deleteModel(t, &deleteBackend{}, 2)
	if !m.DeleteBlocked() {
		t.Fatal("children did not block deletion")
	}
	if frame := strings.Join(m.Content(), "\n"); !strings.Contains(frame, "2 child tasks remain") {
		t.Fatalf("delete card is missing the child blocker:\n%s", frame)
	}
	if cmd := m.Update(specialKey(tea.KeyEnter)); cmd != nil || m.Confirming() {
		t.Fatalf("blocked delete armed: cmd=%v confirm=%v", cmd, m.Confirming())
	}
	m.Update(specialKey(tea.KeyEscape))
	if m.Open() {
		t.Fatal("Esc did not close the blocked delete card")
	}
}

func TestDeleteFailureStaysOpen(t *testing.T) {
	backend := &deleteBackend{err: errors.New("boom")}
	m := deleteModel(t, backend, 0)
	m.Update(specialKey(tea.KeyEnter))
	msg := m.Update(specialKey(tea.KeyEnter))().(DeletedMsg)
	if !m.ApplyDeleted(msg) || !m.Open() {
		t.Fatal("failed deletion closed the card")
	}
	if m.Error() != "boom" || m.Busy() {
		t.Fatalf("error = %q busy = %v", m.Error(), m.Busy())
	}
	if frame := strings.Join(m.Content(), "\n"); !strings.Contains(frame, "! boom") {
		t.Fatalf("failed card is missing the error:\n%s", frame)
	}
}

func TestDeleteIgnoresSaveChord(t *testing.T) {
	backend := &deleteBackend{}
	m := deleteModel(t, backend, 0)
	if cmd := m.Update(ctrlKey('s')); cmd != nil || m.Confirming() {
		t.Fatalf("Ctrl+S armed deletion: cmd=%v confirm=%v", cmd, m.Confirming())
	}
	if len(backend.deleted) != 0 {
		t.Fatalf("Ctrl+S deleted: %v", backend.deleted)
	}
}

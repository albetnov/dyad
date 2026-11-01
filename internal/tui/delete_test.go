package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/editor"
)

func TestTUIDeleteLeafTask(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('D'))
	if m.form.Kind() != editor.KindDelete {
		t.Fatalf("D opened %v, want the delete card", m.form.Kind())
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "DELETE TSK-1") || !strings.Contains(frame, "permanently removes") {
		t.Fatalf("delete card is missing its state:\n%s", frame)
	}
	if line, _ := m.footerLayout(); line != " enter delete  esc cancel" {
		t.Fatalf("delete footer = %q", line)
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if !m.form.Confirming() {
		t.Fatal("first Enter did not arm the deletion")
	}
	if line, _ := m.footerLayout(); line != " enter confirm  esc cancel" {
		t.Fatalf("armed footer = %q", line)
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg, ok := runCmd(t, cmd).(editor.DeletedMsg)
	if !ok || msg.ID != 1 || msg.Err != nil {
		t.Fatalf("delete message = %#v", msg)
	}
	m = applyDeleted(t, m, msg)

	if m.form.Open() {
		t.Fatal("successful deletion left the card open")
	}
	if len(loader.deleted) != 1 || loader.deleted[0] != 1 {
		t.Fatalf("deleted = %v, want TSK-1", loader.deleted)
	}
	if got := m.tree.SelectedID(); got != 2 {
		t.Fatalf("selection after delete = %s, want nearest TSK-2", got)
	}
	if frame := ansi.Strip(m.View().Content); strings.Contains(frame, "TSK-1") {
		t.Fatalf("deleted task is still visible:\n%s", frame)
	}
}

func TestTUIDeleteBlockedByChildren(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('D'))
	if m.form.Kind() != editor.KindDelete {
		t.Fatalf("D opened %v, want the delete card", m.form.Kind())
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "DELETE TSK-2") || !strings.Contains(frame, "2 child tasks remain") {
		t.Fatalf("blocked delete card is missing its state:\n%s", frame)
	}
	if line, _ := m.footerLayout(); line != " esc close" {
		t.Fatalf("blocked footer = %q", line)
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd != nil {
		t.Fatal("blocked delete returned a command")
	}
	if m.form.Confirming() {
		t.Fatal("blocked delete armed")
	}
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.form.Open() {
		t.Fatal("Esc did not close the blocked delete card")
	}
}

func TestTUIDeleteFailureStaysInCard(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	loader.deleteErr = errors.New("delete failed")

	m, _ = send(t, m, keyPress('D'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(editor.DeletedMsg)
	m, _ = send(t, m, msg)

	if m.form.Kind() != editor.KindDelete {
		t.Fatalf("failed delete closed the card: %v", m.form.Kind())
	}
	if !strings.Contains(m.form.Error(), "delete failed") {
		t.Fatalf("form error = %q", m.form.Error())
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! delete failed") {
		t.Fatalf("frame is missing the delete error:\n%s", frame)
	}
	if len(loader.deleted) != 0 {
		t.Fatalf("failed delete removed %v", loader.deleted)
	}
}

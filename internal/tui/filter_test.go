package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/task"
)

func TestFilterCardFlow(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = leader(t, m, 'v', 'f')

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"FILTER", "STATUS", "OWNER", "RELEASE", "CRITERIA", "5/5"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("filter card is missing %q:\n%s", want, frame)
		}
	}

	// Owner is the second facet; Space toggles its first option.
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, _ = send(t, m, specialKey(tea.KeySpace))
	if !m.tree.FilterActive() {
		t.Fatal("toggling an owner option did not filter")
	}
	if got := len(m.tree.Rows()); got != 2 {
		t.Fatalf("rows under unclaimed = %d, want 2", got)
	}

	// The owner sheet is open: Esc returns to the facet list, then closes it.
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "FILTER  owner unclaimed") {
		t.Fatalf("filter strip does not name the owner facet:\n%s", frame)
	}
	if !strings.Contains(frame, "2/5") {
		t.Fatalf("filter strip does not report the match count:\n%s", frame)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.tree.FilterActive() {
		t.Fatal("escape on the tree did not clear the filters")
	}
	if got := len(m.tree.Rows()); got != 5 {
		t.Fatalf("rows after clearing = %d, want 5", got)
	}
}

func TestFilterSheetHints(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = leader(t, m, 'v', 'f')
	if line, _ := m.footerLayout(); !strings.Contains(line, "enter open") {
		t.Fatalf("filter card footer = %q", line)
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if line, _ := m.footerLayout(); !strings.Contains(line, "space toggle") {
		t.Fatalf("filter sheet footer = %q", line)
	}
}

func TestFilterMineUsesAgentLabel(t *testing.T) {
	options := baseOptions()
	options.Agent = task.AgentInfo{Label: "agent-a", Harness: "omp"}
	m, _ := sizedLoaded(t, options, 80, 24)

	m = leader(t, m, 'v', 'f')
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	for range 2 {
		m, _ = send(t, m, keyPress('j'))
	}
	m, _ = send(t, m, specialKey(tea.KeySpace))
	if !m.tree.FilterActive() {
		t.Fatal("mine did not filter")
	}
	rows := m.tree.Rows()
	if len(rows) != 1 || rows[0].Task.ID != 2 {
		t.Fatalf("mine rows = %v, want only TSK-2", rows)
	}
}

func TestFilterCardIgnoresTileKeys(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = leader(t, m, 'v', 'f')
	before := m.tree.SelectedID()

	// New and status act on the selected task, not while the filter owns the
	// tree card.
	m, _ = send(t, m, keyPress('a'))
	if m.form.Open() {
		t.Fatal("a opened the task form while the filter card was open")
	}
	m, _ = send(t, m, keyPress('s'))
	if m.form.Open() {
		t.Fatal("s opened the status picker while the filter card was open")
	}
	if m.tree.SelectedID() != before {
		t.Fatalf("filter keys moved the selection to %s", m.tree.SelectedID())
	}
}

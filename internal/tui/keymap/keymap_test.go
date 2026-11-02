package keymap

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/tui/theme"
)

func allEnabled(Action) bool { return true }

func key(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func TestLeaderDescendsAndRuns(t *testing.T) {
	m := New(theme.New(false, false))
	m.Show(Menu(SurfaceDocket, allEnabled))
	if !m.IsOpen() || m.Title() != "KEYS" {
		t.Fatalf("open = %v title = %q", m.IsOpen(), m.Title())
	}

	if action, handled := m.Update(key('t')); !handled || action != "" {
		t.Fatalf("task group = (%q, %v), want a menu", action, handled)
	}
	if m.Title() != "KEYS \u203a TASK" || len(m.Items()) != 6 {
		t.Fatalf("task menu = %q with %d items", m.Title(), len(m.Items()))
	}

	action, handled := m.Update(key('n'))
	if !handled || action != TaskNew {
		t.Fatalf("new task = (%q, %v)", action, handled)
	}
	if m.IsOpen() {
		t.Fatal("running an action left the index open")
	}
}

func TestLeaderBackAndCancel(t *testing.T) {
	m := New(theme.New(false, false))
	m.Show(Menu(SurfaceDocket, allEnabled))
	m.Update(key('t'))

	if _, handled := m.Update(key('h')); !handled || m.Title() != "KEYS" {
		t.Fatalf("h did not return to the root: %q", m.Title())
	}
	m.Update(key('t'))
	m.Update(key('z'))
	if m.IsOpen() {
		t.Fatal("an unmatched key did not close the index")
	}

	m.Show(Menu(SurfaceDocket, allEnabled))
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.IsOpen() {
		t.Fatal("escape did not close the index")
	}
}

func TestLeaderAvailabilityFiltersGroups(t *testing.T) {
	items := Menu(SurfaceDocket, func(a Action) bool { return a == TaskNew || a == FilesProject })
	if len(items) != 2 {
		t.Fatalf("items = %+v, want task and files", items)
	}
	if len(items[0].Children) != 1 || items[0].Children[0].Action != TaskNew {
		t.Fatalf("task group = %+v", items[0].Children)
	}
	if len(items[1].Children) != 1 || items[1].Children[0].Action != FilesProject {
		t.Fatalf("files group = %+v", items[1].Children)
	}
}

func TestFullReferenceRendersAndScrolls(t *testing.T) {
	m := New(theme.New(false, false))
	m.ShowFull()
	if m.Title() != "KEYS \u00b7 ALL" {
		t.Fatalf("title = %q", m.Title())
	}
	lines := m.Content(56, 8)
	if len(lines) != 8 {
		t.Fatalf("lines = %d, want 8", len(lines))
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "GLOBAL") {
		t.Fatalf("full reference missing GLOBAL:\n%s", joined)
	}
	first := m.Content(56, 8)[0]
	m.Update(key('G'))
	if m.scroll == 0 {
		t.Fatal("G did not scroll the full reference")
	}
	m.Update(key('g'))
	if got := m.Content(56, 8)[0]; got != first || m.scroll != 0 {
		t.Fatalf("g did not return to the top: %q", got)
	}
}

func TestSectionsNameLeaderChords(t *testing.T) {
	for _, section := range Sections() {
		if section.Title == "" || len(section.Rows) == 0 {
			t.Fatalf("empty section: %+v", section)
		}
	}
	joined := ""
	for _, section := range Sections() {
		for _, row := range section.Rows {
			joined += row.Keys + " " + row.Label + "\n"
		}
	}
	for _, want := range []string{"space t n new task", "space f t task files", "space v f filter facets"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("reference is missing %q", want)
		}
	}
}

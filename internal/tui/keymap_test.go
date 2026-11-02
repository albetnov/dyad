package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/editor"
)

func TestLeaderIndexOpensAndRuns(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, specialKey(tea.KeySpace))

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"KEYS", "task", "files", "decisions", "questions", "releases", "view"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("key index is missing %q:\n%s", want, frame)
		}
	}
	if line, _ := m.footerLayout(); !strings.Contains(ansi.Strip(line), "t task") || !strings.Contains(ansi.Strip(line), "esc close") {
		t.Fatalf("key index footer = %q", line)
	}
	if strings.Contains(frame, "\u2554\u2550 KEYS") {
		t.Fatalf("the leader drew a modal instead of the footer:\n%s", frame)
	}

	m, _ = send(t, m, keyPress('t'))
	line, _ := m.footerLayout()
	plain := ansi.Strip(line)
	if !strings.Contains(plain, "TASK") || !strings.Contains(plain, "edit task") {
		t.Fatalf("task index is missing its actions: %q", plain)
	}

	m, _ = send(t, m, keyPress('n'))
	if !m.form.Open() || m.form.Kind() != editor.KindNew {
		t.Fatalf("new task = %v/%v", m.form.Open(), m.form.Kind())
	}
}

func TestLeaderCancelsWithoutRunning(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, specialKey(tea.KeySpace))
	m, _ = send(t, m, keyPress('z'))
	if m.keymap.IsOpen() {
		t.Fatal("unmatched key left the index open")
	}
	if m.form.Open() || m.drawer.Open() {
		t.Fatal("unmatched key ran a command")
	}
}

func TestRetiredSingleKeysDoNothing(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	for _, key := range []rune{'a', 'e', 's', 'c', 'D', 'd', 'Q', 'f', 'F'} {
		m, _ = send(t, m, keyPress(key))
		if m.form.Open() || m.drawer.Open() {
			t.Fatalf("%q still opens a command surface", key)
		}
	}
	if m.tree.FilterOpen() {
		t.Fatal("F still opens the filter card")
	}
}

func TestHelpOpensFullReference(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, keyPress('?'))
	if !m.keymap.IsOpen() || !m.keymap.Full() {
		t.Fatal("? did not open the full reference")
	}
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"KEYS \u00b7 ALL", "GLOBAL", "TASK", "space t n"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("full reference is missing %q:\n%s", want, frame)
		}
	}
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.keymap.IsOpen() {
		t.Fatal("escape did not close the reference")
	}
}

func TestLeaderIsInertWhileTyping(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('/'))
	m, _ = send(t, m, specialKey(tea.KeySpace))
	if m.keymap.IsOpen() {
		t.Fatal("space opened the index while the search line owned the keyboard")
	}
	if m.tree.Query() != " " {
		t.Fatalf("query = %q, want a typed space", m.tree.Query())
	}
}

func TestLeaderContextOnGlance(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, keyPress('1'))
	m, _ = send(t, m, specialKey(tea.KeySpace))

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"task", "files", "releases", "describe project"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("glance index is missing %q:\n%s", want, frame)
		}
	}
	m, _ = send(t, m, keyPress('t'))
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "new task") || strings.Contains(frame, "edit task") {
		t.Fatalf("glance task index = \n%s", frame)
	}
	m, _ = send(t, m, keyPress('h'))
	m, _ = send(t, m, keyPress('f'))
	frame = ansi.Strip(m.View().Content)
	for _, want := range []string{"project files", "add project file"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("glance files index is missing %q:\n%s", want, frame)
		}
	}
}

func TestReleasesPageUsesThree(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('R'))
	if m.page == PageReleases {
		t.Fatal("R still opens the release page")
	}
	m, _ = send(t, m, keyPress('3'))
	if m.page != PageReleases {
		t.Fatalf("page = %v, want releases", m.page)
	}
}

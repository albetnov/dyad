package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/drawer"
)

func typeFinder(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		var cmd tea.Cmd
		m, cmd = send(t, m, keyPress(r))
		if cmd != nil {
			m, _ = send(t, m, runCmd(t, cmd))
		}
	}
	return m
}

func TestFinderSearchesAcrossProjectsAndJumps(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, ctrlKey('f'))
	if !m.finder.IsOpen() {
		t.Fatal("ctrl+f did not open the finder")
	}
	if m.focus != FocusInspector {
		t.Fatalf("focus = %v, want inspector", m.focus)
	}

	m = typeFinder(t, m, "oauth")
	if len(loader.searches) == 0 || loader.searches[len(loader.searches)-1] != "oauth" {
		t.Fatalf("searches = %v", loader.searches)
	}
	if m.finder.Len() != 3 {
		t.Fatalf("results = %d, want TSK-2, ATT-1, and TSK-12", m.finder.Len())
	}
	content := ansi.Strip(strings.Join(m.finder.Content(), "\n"))
	for _, want := range []string{"TASK", "maneku", "TSK-2", "OAuth middleware", "FILE", "ATT-1", "atlas"} {
		if !strings.Contains(content, want) {
			t.Fatalf("finder content missing %q:\n%s", want, content)
		}
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if m.finder.IsOpen() {
		t.Fatal("enter did not close the finder")
	}
	if m.tree.SelectedID() != 2 {
		t.Fatalf("selectedID = %s, want TSK-2", m.tree.SelectedID())
	}
	if m.focus != FocusTree {
		t.Fatalf("focus = %v, want tree", m.focus)
	}
	msg, ok := runCmd(t, cmd).(detailMsg)
	if !ok || msg.taskID != 2 {
		t.Fatalf("detail command = %#v, want TSK-2", msg)
	}
}

func TestFinderExplainsReadOnlyResults(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, ctrlKey('f'))
	m = typeFinder(t, m, "oauth")
	m, _ = send(t, m, specialKey(tea.KeyDown))
	m, _ = send(t, m, specialKey(tea.KeyDown))

	result, _ := m.finder.Selected()
	if result.ID != "TSK-12" {
		t.Fatalf("selected = %s, want TSK-12", result.ID)
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if !m.finder.IsOpen() {
		t.Fatal("a result from another project closed the finder")
	}
	if !strings.Contains(m.finder.Notice(), "atlas") || !strings.Contains(m.finder.Notice(), "scoped") {
		t.Fatalf("notice = %q", m.finder.Notice())
	}
	if m.tree.SelectedID() != 1 {
		t.Fatalf("selectedID = %s, want the tree selection unchanged", m.tree.SelectedID())
	}
}

func TestFinderShowsErrorsAndStaleResultsAreDiscarded(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	loader.searchErr = errors.New("index unavailable")
	m, _ = send(t, m, ctrlKey('f'))
	m = typeFinder(t, m, "oauth")

	content := ansi.Strip(strings.Join(m.finder.Content(), "\n"))
	if !strings.Contains(content, "! index unavailable") {
		t.Fatalf("finder content missing the error:\n%s", content)
	}

	loader.searchErr = nil
	m.findGeneration += 2
	m, _ = send(t, m, findMsg{
		generation: m.findGeneration - 1,
		results:    fixtureSearchResults(),
	})
	if m.finder.Len() != 0 {
		t.Fatalf("stale results = %d, want 0", m.finder.Len())
	}
}

func TestFinderEscCloses(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, ctrlKey('f'))
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.finder.IsOpen() {
		t.Fatal("esc left the finder open")
	}
	if m.focus != FocusTree {
		t.Fatalf("focus = %v, want tree", m.focus)
	}
}

func TestAttachmentDrawerListsFiles(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})
	m, _ = send(t, m, keyPress('f'))

	if !m.drawer.Open() || m.drawer.Kind() != drawer.KindAttachments {
		t.Fatalf("drawer = %v/%v, want attachments", m.drawer.Open(), m.drawer.Kind())
	}
	if m.drawer.Len() != 2 {
		t.Fatalf("attachments = %d, want 2", m.drawer.Len())
	}
	content := ansi.Strip(strings.Join(m.drawer.Content(), "\n"))
	for _, want := range []string{
		"ATT-1  oauth.md",
		"ATT-2  dashboard.png",
		"text/markdown",
		"2 KiB",
		"OAuth flow and refresh-token notes",
		"dyad://attachment/ATT-1",
		"/home/dev/.config/dyad/attachments/proj_1/ab12-oauth.md",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("drawer content missing %q:\n%s", want, content)
		}
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.drawer.Open() {
		t.Fatal("esc left the attachment drawer open")
	}
	if m.focus != FocusTree {
		t.Fatalf("focus = %v, want tree", m.focus)
	}
}

func TestAttachmentDrawerTeachesWhenEmpty(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, detailMsg{taskID: 1, detail: emptyDetail(1)})
	m, _ = send(t, m, keyPress('f'))

	content := ansi.Strip(strings.Join(m.drawer.Content(), "\n"))
	for _, want := range []string{"No files attached to TSK-1.", "dyad attachment add TSK-1 PATH"} {
		if !strings.Contains(content, want) {
			t.Fatalf("empty drawer content missing %q:\n%s", want, content)
		}
	}
}

func TestAttachmentDrawerRefreshesWithDetail(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, cmd := send(t, m, keyPress('f'))
	if cmd == nil {
		t.Fatal("opening the drawer without a loaded detail should request it")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if m.drawer.Len() != 2 {
		t.Fatalf("attachments = %d, want 2", m.drawer.Len())
	}
}

func emptyDetail(id core.TaskID) bundle.Bundle {
	return bundle.Bundle{Task: task.Task{ID: id, ProjectID: 1, Title: "Task " + id.String()}}
}

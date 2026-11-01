package tui

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/tui/drawer"
	uiglance "github.com/albetnov/dyad/internal/tui/glance"
)

func TestInitialPageIsGlance(t *testing.T) {
	loader := newFakeLoader()
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader}
	m := New(t.Context(), backend, baseOptions())
	if m.page != PageGlance {
		t.Fatalf("initial page = %v, want Glance", m.page)
	}
}

func TestGlanceFrameDimensions(t *testing.T) {
	for _, size := range []struct{ width, height int }{
		{120, 30}, {120, 40}, {160, 50}, {100, 28}, {80, 24}, {80, 32}, {60, 24}, {60, 12},
	} {
		m, _ := glanceModel(t, baseOptions(), size.width, size.height)
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != size.height {
			t.Fatalf("%dx%d frame has %d lines", size.width, size.height, len(lines))
		}
		for index, line := range lines {
			if width := ansi.StringWidth(line); width != size.width {
				t.Fatalf("%dx%d line %d width = %d", size.width, size.height, index, width)
			}
		}
	}
}

func TestGlanceShowsQueuesAndBand(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 120, 30)
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{
		"GLANCE", "14D +12", "new", "TASKS", "QUESTIONS", "RELEASES", "FILES",
		"OPEN", "ACTIVE", "HELD", "DONE", "OAuth middleware", "Search GA", "oauth.md",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("glance is missing %q:\n%s", want, frame)
		}
	}
}

func TestGlanceTabCyclesQueues(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	if m.glance.Focus() != uiglance.KindTasks {
		t.Fatalf("focus = %v", m.glance.Focus())
	}
	m, _ = send(t, m, specialKey(tea.KeyTab))
	if m.glance.Focus() != uiglance.KindQuestions {
		t.Fatalf("focus = %v after tab", m.glance.Focus())
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.glance.Focus() != uiglance.KindTasks {
		t.Fatalf("focus = %v after shift+tab", m.glance.Focus())
	}
}

func TestGlanceOpensTask(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if m.page != PageDocket || m.tree.SelectedID() != 4 || m.focus != FocusInspector {
		t.Fatalf("page=%v selected=%v focus=%v", m.page, m.tree.SelectedID(), m.focus)
	}
	if cmd == nil {
		t.Fatal("opening a task did not request its detail")
	}
}

func TestGlanceOpensQuestionDrawer(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if m.page != PageDocket || m.drawer.Kind() != drawer.KindQuestions {
		t.Fatalf("page=%v drawer=%v", m.page, m.drawer.Kind())
	}
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}
	if m.pendingQuestion.Valid() {
		t.Fatal("pending question was not applied")
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "Should claims expire?") {
		t.Fatalf("question drawer did not select the ask:\n%s", frame)
	}
}

func TestGlanceOpensReleasePage(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	for range 2 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if m.page != PageReleases || m.focus != FocusReleaseList {
		t.Fatalf("page=%v focus=%v", m.page, m.focus)
	}
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}
	if item, ok := m.releases.Selected(); !ok || item.Release.ID != 3 {
		t.Fatalf("selected release = %+v, want REL-3", item)
	}
}

func TestGlanceOpensTaskAttachment(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if m.page != PageDocket || m.drawer.Kind() != drawer.KindAttachments {
		t.Fatalf("page=%v drawer=%v", m.page, m.drawer.Kind())
	}
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "oauth.md") {
		t.Fatalf("attachment drawer did not show the file:\n%s", frame)
	}
}

func TestGlanceEscReturnsToDocket(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.page != PageDocket {
		t.Fatalf("page = %v", m.page)
	}
}

func TestGlanceCompactTabsAreClickable(t *testing.T) {
	options := baseOptions()
	options.Mouse = true
	m, _ := glanceModel(t, options, 80, 24)
	// At 80x24 the combined header is 9 rows, one gutter follows, and the
	// LEDGER tab strip is the card's first content row.
	tabY := 1 + 9 + 1 + 1
	frame := ansi.Strip(m.View().Content)
	lines := strings.Split(frame, "\n")
	if len(lines) <= tabY {
		t.Fatalf("tab row %d outside frame", tabY)
	}
	column := strings.Index(lines[tabY], "questions")
	if column < 0 {
		t.Fatalf("tab strip not found on row %d:\n%s", tabY, frame)
	}
	m, _ = send(t, m, tea.MouseClickMsg{X: column + 2, Y: tabY, Button: tea.MouseLeft})
	if m.glance.Focus() != uiglance.KindQuestions {
		t.Fatalf("focus = %v after tab click", m.glance.Focus())
	}
}

type glanceFrame struct {
	name          string
	width, height int
	color, light  bool
	mode          string // "", "empty", "loading", "error"
	tab           int
}

func glanceFrames() []glanceFrame {
	return []glanceFrame{
		{name: "glance_120x30", width: 120, height: 30},
		{name: "glance_120x40", width: 120, height: 40},
		{name: "glance_160x50", width: 160, height: 50},
		{name: "glance_100x28", width: 100, height: 28},
		{name: "glance_80x24", width: 80, height: 24},
		{name: "glance_80x32", width: 80, height: 32},
		{name: "glance_60x24", width: 60, height: 24},
		{name: "glance_60x12", width: 60, height: 12},
		{name: "glance_questions_80x24", width: 80, height: 24, tab: 1},
		{name: "glance_releases_80x24", width: 80, height: 24, tab: 2},
		{name: "glance_files_80x24", width: 80, height: 24, tab: 3},
		{name: "glance_questions_60x12", width: 60, height: 12, tab: 1},
		{name: "glance_empty_80x24", width: 80, height: 24, mode: "empty"},
		{name: "glance_loading_80x24", width: 80, height: 24, mode: "loading"},
		{name: "glance_error_80x24", width: 80, height: 24, mode: "error"},
		{name: "color_glance_120x30", width: 120, height: 30, color: true},
		{name: "color_glance_100x28", width: 100, height: 28, color: true},
		{name: "color_glance_80x24", width: 80, height: 24, color: true},
		{name: "color_glance_60x24", width: 60, height: 24, color: true},
		{name: "color_glance_60x12", width: 60, height: 12, color: true},
		{name: "light_glance_120x30", width: 120, height: 30, color: true, light: true},
		{name: "light_glance_100x28", width: 100, height: 28, color: true, light: true},
		{name: "light_glance_80x24", width: 80, height: 24, color: true, light: true},
		{name: "light_glance_60x24", width: 60, height: 24, color: true, light: true},
		{name: "light_glance_60x12", width: 60, height: 12, color: true, light: true},
	}
}

func buildGlanceFrame(t *testing.T, frame glanceFrame) Model {
	t.Helper()
	options := baseOptions()
	options.Color = frame.color
	loader := newFakeLoader()
	loader.project.Description = "## Local-first ledger\n\nOne database for **tasks, decisions, and questions**, addressed by humans and agents.\n\nFiles live in XDG. Nothing is written into the repository."
	spreadIntake(loader)
	if frame.mode == "empty" {
		loader.project.Description = ""
		loader.tasks = nil
		loader.questions = nil
		loader.releases = nil
		loader.attachments = nil
	}
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader}
	m := New(t.Context(), backend, options)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: frame.width, Height: frame.height})
	if frame.light {
		m, _ = send(t, m, tea.BackgroundColorMsg{Color: color.RGBA{R: 255, G: 255, B: 255, A: 255}})
	}
	m, _ = send(t, m, loadedMsgFor(t, loader))
	switch frame.mode {
	case "loading":
	case "error":
		m, _ = send(t, m, recordsMsg{err: errors.New("questions unavailable")})
		m, _ = send(t, m, attachmentsMsg{err: errors.New("files unavailable")})
	default:
		m, _ = send(t, m, recordsMsg{
			decisions: loader.decisions,
			questions: loader.questions,
			releases:  loader.releases,
		})
		m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
	}
	for range frame.tab {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	return m
}

func TestGlanceFrames(t *testing.T) {
	for _, frame := range glanceFrames() {
		t.Run(frame.name, func(t *testing.T) {
			m := buildGlanceFrame(t, frame)
			got := m.View().Content
			path := filepath.Join("testdata", frame.name+".golden")
			if *updateGolden {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatalf("MkdirAll() error = %v", err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatalf("WriteFile() error = %v", err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile() error = %v", err)
			}
			if got != string(want) {
				t.Fatalf("frame mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}

func TestGlanceProfileEditSaves(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('e'))
	if !m.glance.Modal() {
		t.Fatal("e did not open the profile modal")
	}
	for range len([]rune(m.project.Description)) {
		m, _ = send(t, m, specialKey(tea.KeyBackspace))
	}
	m = typeText(t, m, "## New cover")
	if m.page != PageGlance {
		t.Fatalf("typing in the modal changed the page to %v", m.page)
	}
	m, cmd := send(t, m, ctrlKey('s'))
	if cmd == nil {
		t.Fatal("save returned no command")
	}
	msg, ok := runCmd(t, cmd).(uiglance.DescriptionSavedMsg)
	if !ok {
		t.Fatalf("save returned %T", msg)
	}
	m, _ = send(t, m, msg)
	if m.glance.Modal() {
		t.Fatal("modal stayed open after a successful save")
	}
	if m.project.Description != "## New cover" {
		t.Fatalf("description = %q", m.project.Description)
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "New cover") {
		t.Fatalf("cover did not rerender:\n%s", frame)
	}
}

func TestGlanceProfilePreview(t *testing.T) {
	m, _ := glanceModel(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('e'))
	m = typeText(t, m, "## Cover")
	m, _ = send(t, m, ctrlKey('p'))
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "MARKDOWN") {
		t.Fatalf("preview did not render:\n%s", frame)
	}
	m, _ = send(t, m, ctrlKey('p'))
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "DESC") {
		t.Fatalf("preview did not return to the field:\n%s", frame)
	}
}

func TestGlanceAddFileCompletesAndSaves(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "spec.md"), []byte("# Spec"), 0o600); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	options := baseOptions()
	loader := newFakeLoader()
	loader.project.RootPath = root
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader, Projects: loader}
	m := New(t.Context(), backend, options)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsgFor(t, loader))
	m, _ = send(t, m, recordsMsg{questions: loader.questions, releases: loader.releases})
	m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})

	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, _ = send(t, m, keyPress('a'))
	if !m.glance.Modal() {
		t.Fatal("a on FILES did not open the add-file modal")
	}

	var suggestCmd tea.Cmd
	for _, r := range "sp" {
		m, suggestCmd = send(t, m, keyPress(r))
	}
	if suggestCmd == nil {
		t.Fatal("typing did not request suggestions")
	}
	msg := runCmd(t, suggestCmd).(uiglance.SuggestionsMsg)
	m, _ = send(t, m, msg)

	m, _ = send(t, m, specialKey(tea.KeyTab))
	if !strings.Contains(ansi.Strip(m.View().Content), "spec.md") {
		t.Fatalf("completion did not fill the path:\n%s", ansi.Strip(m.View().Content))
	}

	before := len(loader.attachments)
	m, cmd := send(t, m, ctrlKey('s'))
	if cmd == nil {
		t.Fatal("save returned no command")
	}
	added, ok := runCmd(t, cmd).(uiglance.FileAddedMsg)
	if !ok {
		t.Fatalf("save returned %T", added)
	}
	m, _ = send(t, m, added)
	if m.glance.Modal() {
		t.Fatal("modal stayed open after adding a file")
	}
	if len(loader.attachments) != before+1 {
		t.Fatalf("attachments = %d, want %d", len(loader.attachments), before+1)
	}
	if len(loader.projectFiles) != 1 || !filepath.IsAbs(loader.projectFiles[0]) {
		t.Fatalf("project file path = %v, want an absolute path", loader.projectFiles)
	}
	if m.glance.Focus() != uiglance.KindFiles {
		t.Fatalf("focus = %v, want files", m.glance.Focus())
	}
}

func TestGlanceProjectFileDetail(t *testing.T) {
	m, loader := glanceModel(t, baseOptions(), 80, 24)
	item := loader.attachments[0]
	item.TaskID = nil
	m.glance.OpenFileDetail(item)
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{item.Filename, "TYPE", "SIZE", "PROJECT", "URI"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("file detail is missing %q:\n%s", want, frame)
		}
	}
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.glance.Modal() {
		t.Fatal("escape did not close the file detail")
	}
}

type modalFrame struct {
	name          string
	width, height int
	color, light  bool
	prepare       func(*testing.T, Model, *fakeLoader) Model
}

func modalFrames() []modalFrame {
	return []modalFrame{
		{name: "glance_profile_80x24", width: 80, height: 24, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m, _ = send(t, m, keyPress('e'))
			return m
		}},
		{name: "glance_profile_60x12", width: 60, height: 12, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m, _ = send(t, m, keyPress('e'))
			return m
		}},
		{name: "color_glance_profile_80x24", width: 80, height: 24, color: true, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m, _ = send(t, m, keyPress('e'))
			return m
		}},
		{name: "light_glance_profile_80x24", width: 80, height: 24, color: true, light: true, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m, _ = send(t, m, keyPress('e'))
			return m
		}},
		{name: "glance_preview_80x24", width: 80, height: 24, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m, _ = send(t, m, keyPress('e'))
			m, _ = send(t, m, ctrlKey('p'))
			return m
		}},
		{name: "glance_preview_60x12", width: 60, height: 12, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m, _ = send(t, m, keyPress('e'))
			m, _ = send(t, m, ctrlKey('p'))
			return m
		}},
		{name: "glance_addfile_80x24", width: 80, height: 24, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			for range 3 {
				m, _ = send(t, m, specialKey(tea.KeyTab))
			}
			m, _ = send(t, m, keyPress('a'))
			return m
		}},
		{name: "glance_addfile_sheet_80x24", width: 80, height: 24, prepare: addFileSheet},
		{name: "glance_addfile_60x12", width: 60, height: 12, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			for range 3 {
				m, _ = send(t, m, specialKey(tea.KeyTab))
			}
			m, _ = send(t, m, keyPress('a'))
			return m
		}},
		{name: "glance_file_80x24", width: 80, height: 24, prepare: func(t *testing.T, m Model, loader *fakeLoader) Model {
			item := loader.attachments[0]
			item.TaskID = nil
			m.glance.OpenFileDetail(item)
			return m
		}},
	}
}

func addFileSheet(t *testing.T, m Model, _ *fakeLoader) Model {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"spec.md", "schema.json"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	m.glance.SetProjectRoot(root)
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, _ = send(t, m, keyPress('a'))
	var cmd tea.Cmd
	for _, r := range "s" {
		m, cmd = send(t, m, keyPress(r))
	}
	if cmd != nil {
		m, _ = send(t, m, runCmd(t, cmd))
	}
	return m
}

func TestGlanceModalFrames(t *testing.T) {
	for _, frame := range modalFrames() {
		t.Run(frame.name, func(t *testing.T) {
			options := baseOptions()
			options.Color = frame.color
			m, loader := glanceModel(t, options, frame.width, frame.height)
			if frame.light {
				m, _ = send(t, m, tea.BackgroundColorMsg{Color: color.RGBA{R: 255, G: 255, B: 255, A: 255}})
			}
			m = frame.prepare(t, m, loader)
			got := m.View().Content
			path := filepath.Join("testdata", frame.name+".golden")
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatalf("WriteFile() error = %v", err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile() error = %v", err)
			}
			if got != string(want) {
				t.Fatalf("frame mismatch\n--- got ---\n%s\n--- want ---\n%s", got, string(want))
			}
		})
	}
}

func TestPageSwitchPreservesDocketState(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	selected := m.tree.SelectedID()
	if selected != 2 {
		t.Fatalf("selected = %v, want TSK-2", selected)
	}
	m, cmd := send(t, m, keyPress('1'))
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}
	if m.page != PageGlance {
		t.Fatalf("page = %v after 1", m.page)
	}
	m, cmd = send(t, m, keyPress('2'))
	for _, msg := range runCmds(t, cmd) {
		m, _ = send(t, m, msg)
	}
	if m.page != PageDocket || m.tree.SelectedID() != selected {
		t.Fatalf("page=%v selected=%v", m.page, m.tree.SelectedID())
	}
}

func TestGlanceRowOpensOnSecondClick(t *testing.T) {
	options := baseOptions()
	options.Mouse = true
	m, _ := glanceModel(t, options, 80, 24)
	// At 80x24 the combined header is 9 rows, one gutter follows, and the
	// LEDGER tab strip is the card's first content row.
	tabY := 1 + 9 + 1 + 1
	y := tabY + 2
	m, _ = send(t, m, tea.MouseClickMsg{X: 8, Y: y, Button: tea.MouseLeft})
	if m.page != PageGlance {
		t.Fatal("first click should only select")
	}
	m, _ = send(t, m, tea.MouseClickMsg{X: 8, Y: y, Button: tea.MouseLeft})
	if m.page != PageDocket {
		t.Fatalf("second click did not open the task; page = %v", m.page)
	}
}

func TestGlanceOpensProjectFileDetail(t *testing.T) {
	m, loader := glanceModel(t, baseOptions(), 80, 24)
	projectFile := attachment.Attachment{
		ID:        99,
		ProjectID: 1,
		Filename:  "cover.md",
		Path:      "/home/dev/maneku/cover.md",
		MediaType: "text/markdown",
		Size:      12,
		Caption:   "Project cover",
		CreatedAt: fixedNow(),
	}
	loader.attachments = append(loader.attachments, projectFile)
	m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if !m.glance.Modal() {
		t.Fatal("project file did not open its detail card")
	}
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"cover.md", "PROJECT", "Project cover", "URI"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("project file detail is missing %q:\n%s", want, frame)
		}
	}
}

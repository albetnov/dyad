package tui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/tui/drawer"
	uiglance "github.com/albetnov/dyad/internal/tui/glance"
	"github.com/albetnov/dyad/internal/tui/termimage"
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
	m = leader(t, m, 'p')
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
	m = leader(t, m, 'p')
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
	m = leader(t, m, 'f', 'a')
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

func TestGlanceProjectFileDrawer(t *testing.T) {
	m, loader := glanceModel(t, baseOptions(), 80, 24)
	item := attachment.Attachment{
		ID:        99,
		ProjectID: 1,
		Filename:  "cover.md",
		Path:      "/home/dev/maneku/cover.md",
		MediaType: "text/markdown",
		Size:      12,
		Caption:   "Project cover",
		CreatedAt: fixedNow(),
	}
	content := "# Cover\n\nProject context."
	loader.attachments = append(loader.attachments, item)
	loader.previews[item.ID] = attachment.Preview{
		Attachment: item,
		Data:       []byte(content),
		Size:       int64(len(content)),
	}
	m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if !m.projectDrawerOpen() || !m.drawer.Open() || m.page != PageGlance {
		t.Fatalf("project file drawer = %v/%v on page %v", m.projectDrawerOpen(), m.drawer.Open(), m.page)
	}
	selected, ok := m.drawer.SelectedAttachment()
	if !ok || selected.ID != item.ID {
		t.Fatalf("selected attachment = %v/%v, want %v", selected.ID, ok, item.ID)
	}
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"cover.md", "TYPE", "SIZE", "CAPTION", "Project cover", "URI", "PATH"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("project file drawer is missing %q:\n%s", want, frame)
		}
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("preview returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if !m.drawer.Previewing() {
		t.Fatal("project file did not open the reader")
	}
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "Cover") {
		t.Fatalf("project file reader is missing the document:\n%s", frame)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if !m.drawer.Open() || m.drawer.Previewing() {
		t.Fatal("escape did not return to the project file list")
	}
	m, cmd = send(t, m, keyPress('o'))
	if cmd == nil {
		t.Fatal("system open returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if len(loader.opened) != 1 || loader.opened[0] != item.ID {
		t.Fatalf("opened = %v, want %v", loader.opened, item.ID)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.projectDrawerOpen() || m.drawer.Open() {
		t.Fatal("escape did not close the project file drawer")
	}
}

func TestGlanceProjectFileDrawerFitsFloor(t *testing.T) {
	m, loader := glanceModel(t, baseOptions(), 60, 12)
	item := attachment.Attachment{
		ID:        99,
		ProjectID: 1,
		Filename:  "cover.md",
		Path:      "/home/dev/maneku/cover.md",
		MediaType: "text/markdown",
		Size:      12,
		Caption:   "Project cover",
		CreatedAt: fixedNow(),
	}
	loader.attachments = append(loader.attachments, item)
	m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if !m.projectDrawerOpen() {
		t.Fatal("project file drawer did not open")
	}
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != 12 {
		t.Fatalf("frame has %d lines, want 12", len(lines))
	}
	for index, line := range lines {
		if width := ansi.StringWidth(line); width != 60 {
			t.Fatalf("line %d width = %d, want 60", index, width)
		}
	}
}

func TestGlanceProjectImageUsesReader(t *testing.T) {
	options := baseOptions()
	options.Images = termimage.Support{Kitty: true}
	m, loader := glanceModel(t, options, 80, 24)
	item := attachment.Attachment{
		ID:        99,
		ProjectID: 1,
		Filename:  "cover.png",
		Path:      "/home/dev/maneku/cover.png",
		MediaType: "image/png",
		Size:      128,
		Caption:   "Project cover",
		CreatedAt: fixedNow(),
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 64, 48))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	loader.attachments = append(loader.attachments, item)
	loader.imagePreviews[item.ID] = attachment.ImagePreview{
		Attachment: item,
		PNG:        encoded.Bytes(),
		Width:      64,
		Height:     48,
		Size:       item.Size,
	}
	m, _ = send(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("image preview returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if !m.drawer.ImageMode() {
		t.Fatal("project image did not open the image reader")
	}
	if id, _, _, ok := m.drawer.ImagePlacement(); !ok || id != termimage.ImageID(uint32(item.ID)) {
		t.Fatalf("image placement = %d/%v, want %d", id, ok, termimage.ImageID(uint32(item.ID)))
	}
}

func TestGlanceProjectImageFallbackOpensSystem(t *testing.T) {
	m, loader := glanceModel(t, baseOptions(), 80, 24)
	item := attachment.Attachment{
		ID:        99,
		ProjectID: 1,
		Filename:  "cover.png",
		Path:      "/home/dev/maneku/cover.png",
		MediaType: "image/png",
		Size:      128,
		Caption:   "Project cover",
		CreatedAt: fixedNow(),
	}
	loader.attachments = append(loader.attachments, item)
	m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("system open returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if len(loader.opened) != 1 || loader.opened[0] != core.AttachmentID(item.ID) {
		t.Fatalf("opened = %v, want %v", loader.opened, item.ID)
	}
	if m.drawer.ImageMode() {
		t.Fatal("unsupported terminal opened the image reader")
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
			m = leader(t, m, 'p')
			return m
		}},
		{name: "glance_profile_60x12", width: 60, height: 12, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m = leader(t, m, 'p')
			return m
		}},
		{name: "color_glance_profile_80x24", width: 80, height: 24, color: true, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m = leader(t, m, 'p')
			return m
		}},
		{name: "light_glance_profile_80x24", width: 80, height: 24, color: true, light: true, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m = leader(t, m, 'p')
			return m
		}},
		{name: "glance_preview_80x24", width: 80, height: 24, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m = leader(t, m, 'p')
			m, _ = send(t, m, ctrlKey('p'))
			return m
		}},
		{name: "glance_preview_60x12", width: 60, height: 12, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			m = leader(t, m, 'p')
			m, _ = send(t, m, ctrlKey('p'))
			return m
		}},
		{name: "glance_addfile_80x24", width: 80, height: 24, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			for range 3 {
				m, _ = send(t, m, specialKey(tea.KeyTab))
			}
			m = leader(t, m, 'f', 'a')
			return m
		}},
		{name: "glance_addfile_sheet_80x24", width: 80, height: 24, prepare: addFileSheet},
		{name: "glance_addfile_60x12", width: 60, height: 12, prepare: func(t *testing.T, m Model, _ *fakeLoader) Model {
			for range 3 {
				m, _ = send(t, m, specialKey(tea.KeyTab))
			}
			m = leader(t, m, 'f', 'a')
			return m
		}},
		{name: "glance_file_80x24", width: 80, height: 24, prepare: func(t *testing.T, m Model, loader *fakeLoader) Model {
			item := attachment.Attachment{
				ID:        99,
				ProjectID: 1,
				Filename:  "cover.md",
				Path:      "/home/dev/maneku/cover.md",
				MediaType: "text/markdown",
				Size:      12,
				Caption:   "Project cover",
				CreatedAt: fixedNow(),
			}
			loader.attachments = append(loader.attachments, item)
			m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
			for range 3 {
				m, _ = send(t, m, specialKey(tea.KeyTab))
			}
			m, _ = send(t, m, specialKey(tea.KeyEnter))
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
	m = leader(t, m, 'f', 'a')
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

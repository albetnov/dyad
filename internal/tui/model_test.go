package tui

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

func baseOptions() Options {
	return Options{Color: false, Mouse: false, Motion: false, Now: fixedNow}
}

func keyPress(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func specialKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

func TestLoadBuildsTree(t *testing.T) {
	m, loader := newTestModel(t, baseOptions())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, cmd := send(t, m, loadedMsgFor(t, loader))

	wantDepths := []int{0, 0, 1, 1, 0}
	wantChildren := []bool{false, true, false, false, false}
	if len(m.tree.Rows()) != len(wantDepths) {
		t.Fatalf("rows = %d, want %d", len(m.tree.Rows()), len(wantDepths))
	}
	for i := range wantDepths {
		if m.tree.Rows()[i].Depth != wantDepths[i] {
			t.Fatalf("row %d depth = %d, want %d", i, m.tree.Rows()[i].Depth, wantDepths[i])
		}
		if m.tree.Rows()[i].HasChildren != wantChildren[i] {
			t.Fatalf("row %d hasChildren = %v, want %v", i, m.tree.Rows()[i].HasChildren, wantChildren[i])
		}
		if want := core.TaskID(i + 1); m.tree.Rows()[i].Task.ID != want {
			t.Fatalf("row %d ID = %s, want %s", i, m.tree.Rows()[i].Task.ID, want)
		}
	}
	if m.tree.SelectedIndex() != 0 || m.tree.SelectedID() != 1 {
		t.Fatalf("selection = (%d, %s), want (0, TSK-1)", m.tree.SelectedIndex(), m.tree.SelectedID())
	}

	msg, ok := runCmd(t, cmd).(detailMsg)
	if !ok {
		t.Fatalf("load command returned %T, want detailMsg", msg)
	}
	if msg.taskID != 1 {
		t.Fatalf("detail taskID = %s, want TSK-1", msg.taskID)
	}
	if msg.err != nil {
		t.Fatalf("detail error = %v", msg.err)
	}
}

func TestMoveSelectionLoadsDetail(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)

	m, cmd := send(t, m, keyPress('j'))
	if m.tree.SelectedID() != 2 {
		t.Fatalf("selectedID = %s, want TSK-2", m.tree.SelectedID())
	}
	if msg := runCmd(t, cmd).(detailMsg); msg.taskID != 2 {
		t.Fatalf("detail taskID = %s, want TSK-2", msg.taskID)
	}

	m, cmd = send(t, m, keyPress('k'))
	if m.tree.SelectedID() != 1 {
		t.Fatalf("selectedID = %s, want TSK-1", m.tree.SelectedID())
	}
	if msg := runCmd(t, cmd).(detailMsg); msg.taskID != 1 {
		t.Fatalf("detail taskID = %s, want TSK-1", msg.taskID)
	}
}

func TestCollapseAndExpand(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))

	m, _ = send(t, m, keyPress('h'))
	if len(m.tree.Rows()) != 3 {
		t.Fatalf("rows after collapse = %d, want 3", len(m.tree.Rows()))
	}
	if m.tree.SelectedID() != 2 {
		t.Fatalf("selectedID after collapse = %s, want TSK-2", m.tree.SelectedID())
	}
	for _, r := range m.tree.Rows() {
		if r.Task.ID == 3 || r.Task.ID == 4 {
			t.Fatalf("collapsed tree still shows %s", r.Task.ID)
		}
	}

	m, _ = send(t, m, keyPress('l'))
	if len(m.tree.Rows()) != 5 {
		t.Fatalf("rows after expand = %d, want 5", len(m.tree.Rows()))
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if len(m.tree.Rows()) != 3 {
		t.Fatalf("rows after enter collapse = %d, want 3", len(m.tree.Rows()))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if len(m.tree.Rows()) != 5 {
		t.Fatalf("rows after enter expand = %d, want 5", len(m.tree.Rows()))
	}
}

func TestFoldMovesToParentAndUnfoldToChild(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	if m.tree.SelectedID() != 3 {
		t.Fatalf("selectedID = %s, want TSK-3", m.tree.SelectedID())
	}

	m, _ = send(t, m, keyPress('h'))
	if m.tree.SelectedID() != 2 {
		t.Fatalf("selectedID after fold = %s, want TSK-2", m.tree.SelectedID())
	}
	if len(m.tree.Rows()) != 5 {
		t.Fatalf("folding a leaf changed the rows to %d, want 5", len(m.tree.Rows()))
	}

	m, _ = send(t, m, keyPress('l'))
	if m.tree.SelectedID() != 3 {
		t.Fatalf("selectedID after unfold = %s, want TSK-3", m.tree.SelectedID())
	}
}

func TestSelectionSurvivesRefresh(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	if m.tree.SelectedID() != 3 {
		t.Fatalf("selectedID = %s, want TSK-3", m.tree.SelectedID())
	}

	kept := make([]task.Task, 0, len(loader.tasks))
	for _, task := range loader.tasks {
		if task.ID != 3 {
			kept = append(kept, task)
		}
	}
	m, _ = send(t, m, loadedMsg{project: loader.project, tasks: kept})
	if m.tree.SelectedID() != 4 {
		t.Fatalf("selectedID after refresh = %s, want TSK-4", m.tree.SelectedID())
	}
}

func TestTabTogglesFocus(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)

	m, _ = send(t, m, specialKey(tea.KeyTab))
	if m.focus != FocusInspector {
		t.Fatalf("focus = %v, want FocusInspector", m.focus)
	}
	m, _ = send(t, m, specialKey(tea.KeyTab))
	if m.focus != FocusTree {
		t.Fatalf("focus = %v, want FocusTree", m.focus)
	}
}

func TestEscReturnsToTreeOnlyWhenNarrow(t *testing.T) {
	narrow, _ := sizedLoaded(t, baseOptions(), 60, 24)
	narrow, _ = send(t, narrow, specialKey(tea.KeyTab))
	narrow, _ = send(t, narrow, specialKey(tea.KeyEscape))
	if narrow.focus != FocusTree {
		t.Fatalf("narrow focus after esc = %v, want FocusTree", narrow.focus)
	}

	wide, _ := sizedLoaded(t, baseOptions(), 80, 24)
	wide, _ = send(t, wide, specialKey(tea.KeyTab))
	wide, _ = send(t, wide, specialKey(tea.KeyEscape))
	if wide.focus != FocusInspector {
		t.Fatalf("wide focus after esc = %v, want FocusInspector", wide.focus)
	}
}

func TestQuitKeys(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{keyPress('q'), ctrlKey('c')} {
		m, _ := sizedLoaded(t, baseOptions(), 80, 24)
		_, cmd := send(t, m, key)
		if _, ok := runCmd(t, cmd).(tea.QuitMsg); !ok {
			t.Fatalf("key %q did not quit", key.String())
		}
	}
}

func TestTooSmallState(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 59, 10)
	frame := m.View().Content
	if !strings.Contains(frame, "terminal too small: need 60x12") {
		t.Fatalf("frame missing size message:\n%s", frame)
	}
	if !strings.Contains(frame, "current: 59x10") {
		t.Fatalf("frame missing current size:\n%s", frame)
	}

	_, cmd := send(t, m, keyPress('q'))
	if _, ok := runCmd(t, cmd).(tea.QuitMsg); !ok {
		t.Fatal("q did not quit while the terminal is too small")
	}
}

func TestNoColorHasNoColorSequences(t *testing.T) {
	m, _ := sizedLoaded(t, Options{Color: false, Now: fixedNow}, 80, 24)
	frame := m.View().Content
	if strings.Contains(frame, "\x1b[38") || strings.Contains(frame, "\x1b[48") {
		t.Fatalf("frame contains color sequences with color disabled:\n%q", frame)
	}
	if !strings.Contains(frame, "\x1b[7m") {
		t.Fatalf("frame is missing reverse video for the header and the selection:\n%q", frame)
	}
}

func TestInspectorContent(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 40)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{
		"IN PROGRESS",
		"PARTIAL 60%",
		"reason DEC-3",
		"agent-a · omp · deepseek-v4.1-flash",
		"[SELF-REPORTED]",
		"claimed 42m ago · moved 6m ago",
		"src/auth/**",
		"[x] Unit tests pass",
		"[ ] Integration test passes",
		"DEC-1  Use WAL mode",
		"DEC-3  Defer refresh token rotation",
		"Q-1  Should claims expire?  high",
		"Q-2  Which cookie flags?  medium",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("frame missing %q:\n%s", want, frame)
		}
	}
	if strings.Contains(frame, "sess-") {
		t.Fatalf("frame leaks the claim session ID:\n%s", frame)
	}
}

func TestInspectorScroll(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 14)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})
	wantMax := m.inspect.MaxOffset()
	if wantMax <= 0 {
		t.Fatalf("maxInspectorOffset() = %d, want the card to overflow", wantMax)
	}

	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, keyPress('j'))
	if m.inspect.Offset() != 1 {
		t.Fatalf("inspectorOffset after j = %d, want 1", m.inspect.Offset())
	}

	m, _ = send(t, m, keyPress('G'))
	if m.inspect.Offset() != wantMax {
		t.Fatalf("inspectorOffset after G = %d, want %d", m.inspect.Offset(), wantMax)
	}
	m, _ = send(t, m, keyPress('g'))
	if m.inspect.Offset() != 0 {
		t.Fatalf("inspectorOffset after g = %d, want 0", m.inspect.Offset())
	}
}

func TestDetailErrorLine(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, err: errors.New("boom")})

	frame := m.View().Content
	if !strings.Contains(frame, "! boom") {
		t.Fatalf("frame missing detail error:\n%s", frame)
	}
}

func TestStaleDetailIgnored(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	fresh := fixtureDetail()[2]
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fresh})

	m, _ = send(t, m, detailMsg{taskID: 1, detail: bundle.Bundle{Task: task.Task{ID: 1, Title: "stale"}}})
	if m.inspect.Detail().Task.ID != 2 {
		t.Fatalf("detail task = %s, want TSK-2", m.inspect.Detail().Task.ID)
	}
	if m.inspect.Detail().Task.Title != "OAuth middleware" {
		t.Fatalf("detail title = %q, want OAuth middleware", m.inspect.Detail().Task.Title)
	}
}

func TestLoadErrorState(t *testing.T) {
	loader := &fakeLoader{loadErr: errors.New("db offline")}
	options := baseOptions()
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader}
	m := docketModel(New(context.Background(), backend, options))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsg{err: loader.loadErr})

	frame := m.View().Content
	if !strings.Contains(frame, "! db offline") {
		t.Fatalf("frame missing the load error:\n%s", frame)
	}
	if !strings.Contains(frame, "r retry") {
		t.Fatalf("frame missing the retry hint:\n%s", frame)
	}
	if line, _ := m.footerLayout(); line != " q quit  r refresh" {
		t.Fatalf("footer = %q, want the offline hints", line)
	}

	_, cmd := send(t, m, keyPress('r'))
	var msg loadedMsg
	found := false
	for _, reply := range runCmds(t, cmd) {
		if load, ok := reply.(loadedMsg); ok {
			msg, found = load, true
		}
	}
	if !found {
		t.Fatal("retry did not return a loadedMsg")
	}
	if msg.err == nil {
		t.Fatal("retry did not report the load error")
	}
}

func TestSpinnerAppearsAfterDelay(t *testing.T) {
	options := baseOptions()
	options.Motion = true
	m, _ := sizedLoaded(t, options, 80, 24)
	m.refreshing = true

	m, _ = send(t, m, tickMsg{})
	m, _ = send(t, m, tickMsg{})
	header := strings.SplitN(m.View().Content, "\n", 2)[0]
	if !strings.Contains(header, "loading") {
		t.Fatalf("header = %q, want loading", header)
	}
	spinner := false
	for _, frame := range spinnerFrames {
		if strings.Contains(header, frame) {
			spinner = true
		}
	}
	if !spinner {
		t.Fatalf("header = %q, want a spinner frame", header)
	}

	m, _ = send(t, m, loadedMsgFor(t, newFakeLoader()))
	m, cmd := send(t, m, tickMsg{})
	header = strings.SplitN(m.View().Content, "\n", 2)[0]
	if !strings.Contains(header, "in flight") {
		t.Fatalf("header = %q, want the live counts", header)
	}
	if cmd != nil {
		t.Fatalf("idle tick returned a command, want nil")
	}
}

func TestScrollEasesWithMotion(t *testing.T) {
	options := baseOptions()
	options.Motion = true
	m, _ := sizedLoaded(t, options, 80, 14)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})
	wantMax := m.inspect.MaxOffset()
	m, _ = send(t, m, specialKey(tea.KeyTab))

	m, cmd := send(t, m, keyPress('G'))
	if m.inspect.Target() != wantMax {
		t.Fatalf("scrollTarget = %d, want %d", m.inspect.Target(), wantMax)
	}
	if m.inspect.Offset() != 0 {
		t.Fatalf("inspectorOffset = %d, want 0 before easing", m.inspect.Offset())
	}
	if cmd == nil {
		t.Fatal("G returned no tick command with motion enabled")
	}

	for tickCount := 0; m.inspect.Offset() != wantMax; tickCount++ {
		if tickCount > 100 {
			t.Fatalf("easing stalled at %d, want %d", m.inspect.Offset(), wantMax)
		}
		m, cmd = send(t, m, tickMsg{})
		if m.inspect.Offset() != wantMax && cmd == nil {
			t.Fatalf("easing stopped early at %d, want %d", m.inspect.Offset(), wantMax)
		}
	}
	if cmd := m.startTicks(); cmd != nil {
		t.Fatal("settled easing still arms a tick")
	}
}

func TestScrollJumpsWithoutMotion(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 14)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: 2, detail: fixtureDetail()[2]})
	wantMax := m.inspect.MaxOffset()
	m, _ = send(t, m, specialKey(tea.KeyTab))

	m, cmd := send(t, m, keyPress('G'))
	if m.inspect.Offset() != wantMax {
		t.Fatalf("inspectorOffset = %d, want %d", m.inspect.Offset(), wantMax)
	}
	if cmd != nil {
		t.Fatal("G returned a tick command without motion")
	}
}

func TestRailDrawsDelayWindows(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	if got := m.railWidth(); got != railCells {
		t.Fatalf("railWidth() = %d, want %d", got, railCells)
	}

	lines := strings.Split(m.View().Content, "\n")
	edge := ansi.Strip(lines[1])
	if !strings.Contains(edge, "TASKS") || !strings.Contains(edge, "IDLE") || !strings.Contains(edge, "20m") {
		t.Fatalf("card edge = %q, want TASKS, IDLE and the 20m delay", edge)
	}

	// The task ID names the tile, so the meter is read from its claim row.
	bars := map[string]int{}
	delays := map[string]string{}
	for i, line := range lines {
		plain := ansi.Strip(line)
		id := ""
		for _, candidate := range []string{"TSK-1", "TSK-2", "TSK-3"} {
			if at := strings.Index(plain, "\u256d\u2500 "+candidate); at >= 0 && at < m.treeWidth {
				id = candidate
			}
		}
		if id == "" || i+2 >= len(lines) {
			continue
		}
		claim := strings.TrimRight(ansi.Truncate(ansi.Strip(lines[i+2]), m.treeWidth, ""), "\u2551\u2502 ")
		bars[id] = strings.Count(claim, "\u2501")
		if fields := strings.Fields(claim); len(fields) > 0 {
			delays[id] = fields[len(fields)-1]
		}
		if strings.Contains(plain, "\u2501") {
			t.Fatalf("%s drew a bar on its title row: %q", id, plain)
		}
	}
	if bars["TSK-3"] != railCells {
		t.Fatalf("longest delay (TSK-3) drew %d cells, want %d", bars["TSK-3"], railCells)
	}
	if bars["TSK-2"] <= 0 || bars["TSK-2"] >= railCells {
		t.Fatalf("TSK-2 delay drew %d cells, want a shorter bar than the longest", bars["TSK-2"])
	}
	if bars["TSK-1"] != 0 {
		t.Fatalf("done task TSK-1 drew %d cells, want no bar", bars["TSK-1"])
	}
	if delays["TSK-3"] != "20m" || delays["TSK-2"] != "6m" {
		t.Fatalf("delays = %v, want TSK-3 20m and TSK-2 6m", delays)
	}
}

func TestRailWidthSteps(t *testing.T) {
	at := func(width int) int {
		m, _ := sizedLoaded(t, baseOptions(), width, 24)
		return m.railWidth()
	}
	if got := at(80); got != 0 {
		t.Fatalf("railWidth() = %d, want 0 at 80 columns", got)
	}
	if got := at(90); got != railNarrow {
		t.Fatalf("railWidth() = %d, want %d at 90 columns", got, railNarrow)
	}
	if got := at(120); got != railCells {
		t.Fatalf("railWidth() = %d, want %d at 120 columns", got, railCells)
	}

	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	unclaimed, _ := sizedLoaded(t, baseOptions(), 120, 30)
	unclaimed.tasks = []task.Task{{ID: 1, ProjectID: 1, Title: "Unclaimed", Status: task.StatusUnassigned}}
	unclaimed.tree.SetTasks(unclaimed.tasks)
	if got := unclaimed.railWidth(); got != 0 {
		t.Fatalf("railWidth() = %d, want 0 when no record carries a claim", got)
	}
	for _, line := range strings.Split(m.View().Content, "\n") {
		if strings.Contains(line, "----") {
			t.Fatalf("frame drew a rail below the threshold: %q", line)
		}
	}
}

func TestColorFrameUsesCommittedPalette(t *testing.T) {
	options := Options{Color: true, Now: fixedNow}
	m, _ := sizedLoaded(t, options, 120, 30)
	frame := m.View().Content

	for _, want := range []struct{ name, code string }{
		{"header ground", "48;5;235m"},
		{"amber ink", "38;5;214"},
		{"motion ink", "38;5;43"},
		{"held ink", "38;5;203"},
	} {
		if !strings.Contains(frame, want.code) {
			t.Fatalf("frame is missing the %s (%q):\n%q", want.name, want.code, frame)
		}
	}
}

func TestRailKeepsYoungClaimsVisible(t *testing.T) {
	tasks := []task.Task{{
		ID: 1, ProjectID: 1, Number: 1, Title: "Fresh claim", Status: task.StatusInProgress,
		ClaimedAt: &baseTime, CreatedAt: baseTime, UpdatedAt: baseTime,
	}}
	loader := &fakeLoader{project: fixtureProject(), tasks: tasks}
	options := baseOptions()
	options.Now = func() time.Time { return baseTime }
	m := docketModel(New(context.Background(), Backend{Loader: loader}, options))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, loadedMsg{project: fixtureProject(), tasks: tasks})

	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	for i, line := range lines {
		if at := strings.Index(line, "\u256d\u2500 TSK-1"); at < 0 || at >= m.treeWidth {
			continue
		}
		if i+2 >= len(lines) {
			t.Fatal("the fresh claim tile has no claim row")
		}
		if got := strings.Count(lines[i+2], "\u2501"); got < 2 {
			t.Fatalf("fresh claim drew %d cells, want at least 2: %q", got, lines[i+2])
		}
		return
	}
	t.Fatalf("fresh claim tile is not on screen:\n%s", strings.Join(lines, "\n"))
}

func TestNarrowTreeShowsStateStamps(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 60, 36)
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"DONE", "IN PROGRESS", "REVIEW", "BLOCKED", "OPEN"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("narrow tree is missing the %q stamp: \n%s", want, frame)
		}
	}
	first := strings.Split(frame, "\n")[1]
	if strings.Contains(first, "IDLE") {
		t.Fatalf("narrow tree kept the idle meter: %q", first)
	}
}

func TestFocusChangesSelectionTreatment(t *testing.T) {
	tree := func(m Model) string {
		for _, line := range strings.Split(m.View().Content, "\n") {
			plain := ansi.Strip(line)
			if strings.HasPrefix(plain, "\u2551") || strings.HasPrefix(plain, "\u2502") {
				if strings.Contains(plain, "OAuth") {
					return line
				}
			}
		}
		return ""
	}

	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	if line := tree(m); !strings.Contains(line, "7m") {
		t.Fatalf("focused selection is not reverse video: %q", line)
	}

	m, _ = send(t, m, specialKey(tea.KeyTab))
	if line := tree(m); !strings.Contains(line, "\x1b[4m") || strings.Contains(line, "\x1b[7m") {
		t.Fatalf("unfocused selection is not underlined: %q", line)
	}
}

func TestHeaderShowsFreshness(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	header := strings.SplitN(ansi.Strip(m.View().Content), "\n", 2)[0]
	if !strings.Contains(header, "updated 2m ago") {
		t.Fatalf("header = %q, want the freshness line", header)
	}
	if !strings.Contains(header, "mono") {
		t.Fatalf("header = %q, want the mono tag that explains the missing colour", header)
	}
}

func TestLightBackgroundSwapsPalette(t *testing.T) {
	options := Options{Color: true, Now: fixedNow}
	m, _ := sizedLoaded(t, options, 120, 30)
	m, _ = send(t, m, tea.BackgroundColorMsg{Color: color.RGBA{R: 255, G: 255, B: 255, A: 255}})

	frame := m.View().Content
	if !strings.Contains(frame, "38;5;30") {
		t.Fatalf("light frame is missing the adapted motion colour:\n%q", frame)
	}
	if strings.Contains(frame, "38;5;43") {
		t.Fatalf("light frame kept the dark motion colour:\n%q", frame)
	}
	if !m.light {
		t.Fatal("model did not record the light background")
	}
}

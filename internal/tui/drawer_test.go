package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/tui/drawer"
)

func TestSearchFiltersLiveAndKeepsAncestors(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('/'))
	if !m.tree.Editing() || m.focus != FocusTree {
		t.Fatalf("search = %v focus = %v, want the tree query line", m.tree.Editing(), m.focus)
	}
	m = typeText(t, m, "route")

	want := []int{2, 3}
	if len(m.tree.Rows()) != len(want) {
		t.Fatalf("rows = %d, want %d", len(m.tree.Rows()), len(want))
	}
	for i, id := range want {
		if m.tree.Rows()[i].Task.ID != coreID(id) {
			t.Fatalf("row %d = %s, want TSK-%d", i, m.tree.Rows()[i].Task.ID, id)
		}
	}
	if m.tree.SelectedID() != 2 {
		t.Fatalf("selected = %s, want the first match TSK-2", m.tree.SelectedID())
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "/route") {
		t.Fatalf("tree card is missing the search query:\n%s", frame)
	}
	if strings.Contains(frame, "TSK-1") || strings.Contains(frame, "TSK-5") {
		t.Fatalf("frame still shows non-matching tasks:\n%s", frame)
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if m.tree.Editing() {
		t.Fatal("enter did not apply the query")
	}
	if len(m.tree.Rows()) != 2 {
		t.Fatalf("applied query rows = %d, want 2", len(m.tree.Rows()))
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.tree.Query() != "" || len(m.tree.Rows()) != 5 {
		t.Fatalf("esc left query = %q with %d rows, want the full tree", m.tree.Query(), len(m.tree.Rows()))
	}
}

func TestSearchMatchesTaskID(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('/'))
	m = typeText(t, m, "tsk-4")

	want := []int{2, 4}
	if len(m.tree.Rows()) != len(want) {
		t.Fatalf("rows = %d, want %d (match plus its parent)", len(m.tree.Rows()), len(want))
	}
	for i, id := range want {
		if m.tree.Rows()[i].Task.ID != coreID(id) {
			t.Fatalf("row %d = %s, want TSK-%d", i, m.tree.Rows()[i].Task.ID, id)
		}
	}
}

func TestSearchEmptyResultAndBackspace(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('/'))
	m = typeText(t, m, "zzz")
	if len(m.tree.Rows()) != 0 {
		t.Fatalf("rows = %d, want no matches", len(m.tree.Rows()))
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "No tasks match /zzz.") || !strings.Contains(frame, "esc clears the filter") {
		t.Fatalf("empty-search frame:\n%s", frame)
	}

	m, _ = send(t, m, specialKey(tea.KeyBackspace))
	if m.tree.Query() != "zz" {
		t.Fatalf("query = %q, want zz", m.tree.Query())
	}
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.tree.Query() != "" || len(m.tree.Rows()) != 5 {
		t.Fatalf("esc left query = %q with %d rows", m.tree.Query(), len(m.tree.Rows()))
	}

	// Applying an empty-result search leaves no selection; clearing it must
	// reload the detail for the task selected by the restored tree.
	m, _ = send(t, m, keyPress('/'))
	m = typeText(t, m, "zzz")
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if m.tree.SelectedID() != 0 {
		t.Fatalf("selected = %s, want no selection on an empty result", m.tree.SelectedID())
	}
	m, cmd := send(t, m, specialKey(tea.KeyEscape))
	if m.tree.SelectedID() != 1 {
		t.Fatalf("selected after clear = %s, want TSK-1", m.tree.SelectedID())
	}
	if cmd == nil {
		t.Fatal("clearing the filter did not request the restored detail")
	}
	if msg := runCmd(t, cmd).(detailMsg); msg.taskID != 1 {
		t.Fatalf("detail task = %s, want TSK-1", msg.taskID)
	}
}

func TestSearchDoesNotStealTextKeys(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('/'))
	m, cmd := send(t, m, keyPress('q'))
	if cmd != nil {
		t.Fatal("q while searching returned a command")
	}
	if m.tree.Query() != "q" {
		t.Fatalf("query = %q, want q", m.tree.Query())
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	_, cmd = send(t, m, keyPress('q'))
	if cmd == nil {
		t.Fatal("q after applying the search did not quit")
	}
	if _, ok := runCmd(t, cmd).(tea.QuitMsg); !ok {
		t.Fatalf("q returned %T, want QuitMsg", cmd)
	}
}

func TestDecisionDrawerListsAndNavigates(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, cmd := leaderCmd(t, m, 'd')
	if m.drawer.Kind() != drawer.KindDecisions || m.focus != FocusInspector {
		t.Fatalf("drawer = %v focus = %v", m.drawer.Kind(), m.focus)
	}
	if cmd == nil {
		t.Fatal("opening the drawer did not request records")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if !m.recordsLoaded || len(m.decisions) != 3 {
		t.Fatalf("records loaded = %v, decisions = %d", m.recordsLoaded, len(m.decisions))
	}
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{
		"DECISIONS", "DEC-2", "proposed", "Adopt relative path scopes",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("decision drawer is missing %q:\n%s", want, frame)
		}
	}

	m, _ = send(t, m, keyPress('j'))
	if m.drawer.Index() != 1 {
		t.Fatalf("drawerIndex = %d, want 1", m.drawer.Index())
	}
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "Defer refresh token rotation") || !strings.Contains(frame, "accepted") {
		t.Fatalf("drawer did not follow the selection:\n%s", frame)
	}

	m, _ = send(t, m, keyPress('G'))
	if m.drawer.Index() != 2 {
		t.Fatalf("drawerIndex after G = %d, want 2", m.drawer.Index())
	}
	for range 4 {
		m, _ = send(t, m, specialKey(tea.KeyPgDown))
	}
	frame = ansi.Strip(m.View().Content)
	for _, want := range []string{"WAL with a single process connection", "internal/store/**"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("scrolling the drawer detail did not reveal %q:\n%s", want, frame)
		}
	}
	m, _ = send(t, m, keyPress('g'))
	if m.drawer.Index() != 0 {
		t.Fatalf("drawerIndex after g = %d, want 0", m.drawer.Index())
	}
	m, _ = send(t, m, keyPress('f'))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if m.drawer.ActiveFilter() != "PROPOSED" || m.drawer.Len() != 1 {
		t.Fatalf("decision filter = %s with %d rows, want PROPOSED/1", m.drawer.ActiveFilter(), m.drawer.Len())
	}
}

func TestQuestionDrawerFilterAndSort(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, cmd := leaderCmd(t, m, 'q')
	m, _ = send(t, m, runCmd(t, cmd))
	questions := fixtureQuestions()
	questions = append(questions,
		question.Question{ID: 3, Number: 3, Question: "Resolved critical", Priority: question.PriorityCritical, Status: question.StatusResolved},
		question.Question{ID: 4, Number: 4, Question: "Open critical", Priority: question.PriorityCritical, Status: question.StatusOpen},
	)
	m.drawer.SetRecords(m.decisions, questions)
	if m.drawer.Len() != 3 || !m.drawer.SelectQuestion(core.QuestionID(4)) || m.drawer.Index() != 0 {
		t.Fatalf("default open questions = %d at index %d, want critical Q-4 first", m.drawer.Len(), m.drawer.Index())
	}
	if !m.drawer.SelectQuestion(core.QuestionID(3)) {
		t.Fatal("resolved queue question was not revealed")
	}
	if m.drawer.ActiveFilter() != "ALL" || m.drawer.Len() != 4 || m.drawer.Index() != 3 {
		t.Fatalf("filter/count/index = %s/%d/%d, want ALL/4/3", m.drawer.ActiveFilter(), m.drawer.Len(), m.drawer.Index())
	}

	m, _ = send(t, m, keyPress('s'))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if m.drawer.ActiveSort() != "NEWEST" || m.drawer.Len() != 4 {
		t.Fatalf("sort/count = %s/%d", m.drawer.ActiveSort(), m.drawer.Len())
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "ALL") || !strings.Contains(frame, "NEWEST") {
		t.Fatalf("active controls missing from drawer header:\n%s", frame)
	}
}

func TestQuestionDrawer(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, cmd := leaderCmd(t, m, 'q')
	if m.drawer.Kind() != drawer.KindQuestions {
		t.Fatalf("drawer = %v, want questions", m.drawer.Kind())
	}
	m, _ = send(t, m, runCmd(t, cmd))

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{
		"QUESTIONS", "Q-1", "Should claims expire?", "PRIORITY", "high",
		"CONTEXT", "Stale claims may hide abandoned", "work.",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("question drawer is missing %q:\n%s", want, frame)
		}
	}

	m, _ = send(t, m, keyPress('j'))
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "Which cookie flags?") || !strings.Contains(frame, "medium") {
		t.Fatalf("question drawer did not follow the selection:\n%s", frame)
	}
}

func TestDrawerTogglesAndEscapes(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = leaderCmd(t, m, 'd')
	m, cmd := leaderCmd(t, m, 'd')
	if cmd != nil || m.drawer.Kind() != drawer.KindNone || m.focus != FocusTree {
		t.Fatalf("second d did not close the drawer")
	}

	m, _ = leaderCmd(t, m, 'd')
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.drawer.Kind() != drawer.KindNone || m.focus != FocusTree {
		t.Fatalf("esc did not close the drawer")
	}
}

func TestDrawerUnavailableWithoutCatalog(t *testing.T) {
	loader := newFakeLoader()
	m := docketModel(New(t.Context(), Backend{Loader: loader}, baseOptions()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsgFor(t, loader))

	m, cmd := leaderCmd(t, m, 'd')
	if cmd != nil {
		t.Fatal("a missing catalog returned a command")
	}
	if m.recordsErr == nil {
		t.Fatal("recordsErr is nil, want an unavailable message")
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! record drawers are unavailable") {
		t.Fatalf("frame is missing the drawer error:\n%s", frame)
	}
}

// coreID keeps search expectations terse while staying typed.
func coreID(id int) core.TaskID {
	return core.TaskID(id)
}

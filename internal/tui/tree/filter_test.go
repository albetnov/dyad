package tree

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

type filterFixture struct {
	tasks []task.Task
	now   time.Time
}

func newFilterFixture() filterFixture {
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	parent := core.TaskID(1)
	release1 := core.ReleaseID(1)
	release2 := core.ReleaseID(2)
	ratio := 0.6
	mine := "alice"
	other := "bob"
	claimed := now.Add(-2 * time.Hour)
	stale := now.Add(-30 * time.Hour)
	updated := now.Add(-36 * time.Minute)
	return filterFixture{
		now: now,
		tasks: []task.Task{
			{ID: 1, Number: 1, Title: "Phase", Status: task.StatusUnassigned, ReleaseID: &release1,
				ReleaseNumber: new(core.ReleaseNumber(1)), UpdatedAt: updated},
			{ID: 2, Number: 2, ParentID: &parent, Title: "Active child", Status: task.StatusInProgress,
				ReleaseID: &release1, ReleaseNumber: new(core.ReleaseNumber(1)),
				PathScopes:         []string{"internal/auth/**", "tests/auth_test.go"},
				AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "one", Satisfied: true}, {Text: "two"}},
				CompletionRatio:    &ratio, ClaimedBy: &mine, ClaimedAt: &claimed, UpdatedAt: updated},
			{ID: 3, Number: 3, ParentID: &parent, Title: "Done child", Status: task.StatusDone,
				ReleaseID: &release2, ReleaseNumber: new(core.ReleaseNumber(2)),
				AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "shipped", Satisfied: true}},
				UpdatedAt:          updated},
			{ID: 4, Number: 4, Title: "Loose work", Status: task.StatusBlocked,
				ClaimedBy: &other, ClaimedAt: &stale, UpdatedAt: updated},
		},
	}
}

func (f filterFixture) model() Model {
	m := New(theme.New(false, false), keys.Default(), func() time.Time { return f.now })
	m.SetLoadState(true, nil)
	m.SetTasks(f.tasks)
	m.SetSelf("alice")
	return m
}

func TestFilterStatusKeepsAncestors(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.filter.toggle(facetStatus, string(task.StatusInProgress))
	m.rebuild()

	if got := visibleIDs(&m); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("rows = %v, want the phase and its active child", got)
	}
	if m.matched != 1 {
		t.Fatalf("matched = %d, want 1", m.matched)
	}
}

func TestFilterOwnership(t *testing.T) {
	for _, c := range []struct {
		owner string
		want  []core.TaskID
	}{
		{ownerMine, []core.TaskID{1, 2}},
		{ownerUnclaimed, []core.TaskID{1, 3}},
		{ownerClaimed, []core.TaskID{1, 2, 4}},
	} {
		f := newFilterFixture()
		m := f.model()
		m.filter.toggle(facetOwner, c.owner)
		m.rebuild()
		got := visibleIDs(&m)
		if len(got) != len(c.want) {
			t.Fatalf("%s rows = %v, want %v", c.owner, got, c.want)
		}
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Fatalf("%s rows = %v, want %v", c.owner, got, c.want)
			}
		}
	}
}

func TestFilterReleaseAndCriteria(t *testing.T) {
	f := newFilterFixture()

	m := f.model()
	m.filter.toggle(facetRelease, "REL-1")
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 2 || got[1] != 2 {
		t.Fatalf("REL-1 rows = %v, want the release's tasks", got)
	}

	m = f.model()
	m.filter.toggle(facetRelease, releaseUnassigned)
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 1 || got[0] != 4 {
		t.Fatalf("unreleased rows = %v, want the loose task", got)
	}

	m = f.model()
	m.filter.toggle(facetCriteria, criteriaMet)
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 2 || got[1] != 3 {
		t.Fatalf("met rows = %v, want the done child", got)
	}

	m = f.model()
	m.filter.toggle(facetCriteria, criteriaUnmet)
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 2 || got[1] != 2 {
		t.Fatalf("unmet rows = %v, want the active child", got)
	}

	m = f.model()
	m.filter.toggle(facetCriteria, criteriaPartial)
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 2 || got[1] != 2 {
		t.Fatalf("partial rows = %v, want the active child", got)
	}
}

func TestFilterStaleOwnership(t *testing.T) {
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	claimed := now.Add(-30 * time.Hour)
	owner := "bob"
	m := New(theme.New(false, false), keys.Default(), func() time.Time { return now })
	m.SetTasks([]task.Task{
		{ID: 1, Title: "Quiet", Status: task.StatusInProgress, ClaimedBy: &owner, ClaimedAt: &claimed, UpdatedAt: claimed},
		{ID: 2, Title: "Moving", Status: task.StatusInProgress, ClaimedBy: &owner, ClaimedAt: &claimed, UpdatedAt: now.Add(-time.Minute)},
	})
	m.filter.toggle(facetOwner, ownerStale)
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 1 || got[0] != 1 {
		t.Fatalf("stale rows = %v, want the quiet claim", got)
	}
}

func TestFacetCountsFollowSiblingFacets(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.filter.toggle(facetOwner, ownerUnclaimed)
	m.rebuild()

	// Three records are unclaimed; the done child is the only one with a
	// satisfied criterion set, and all four records exist before the status
	// facet itself narrows anything.
	if got := m.optionCount(facetStatus, string(task.StatusUnassigned)); got != 1 {
		t.Fatalf("open count = %d, want 1", got)
	}
	if got := m.optionCount(facetStatus, string(task.StatusDone)); got != 1 {
		t.Fatalf("done count = %d, want 1", got)
	}
	if got := m.optionCount(facetStatus, string(task.StatusInProgress)); got != 0 {
		t.Fatalf("active count = %d, want 0 under the unclaimed owner", got)
	}
}

func TestFilterStripAndCard(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.SetGeometry(56, 20, 0)
	m.SetFocus(true)
	m.filter.toggle(facetStatus, string(task.StatusInProgress))
	m.rebuild()

	strip := m.filterStrip(56)
	plain := ansi.Strip(strip)
	if !strings.Contains(plain, "FILTER  status active") {
		t.Fatalf("filter strip = %q", plain)
	}
	if !strings.Contains(plain, "1/4") {
		t.Fatalf("filter strip has no count: %q", plain)
	}

	m.OpenFilter()
	card := strings.Join(m.filterCard(56), "\n")
	for _, want := range []string{"STATUS", "OWNER", "RELEASE", "CRITERIA", "active"} {
		if !strings.Contains(card, want) {
			t.Fatalf("filter card is missing %q:\n%s", want, card)
		}
	}
	if m.FilterTitle() != "FILTER" || m.FilterRight() != "1/4" {
		t.Fatalf("filter card edge = %q %q", m.FilterTitle(), m.FilterRight())
	}
}

func TestEmptyFilteredTaskHintsUseCurrentBindings(t *testing.T) {
	f := newFilterFixture()
	for _, query := range []string{"", "missing"} {
		m := f.model()
		m.SetGeometry(56, 8, 0)
		m.filter.toggle(facetStatus, string(task.StatusCancelled))
		m.query = query
		m.rebuild()

		frame := strings.Join(m.Content(), "\n")
		if !strings.Contains(frame, "space v f adjusts · esc clears") {
			t.Fatalf("empty filtered view for query %q has stale or missing key hints:\n%s", query, frame)
		}
		if strings.Contains(frame, "F adjusts") {
			t.Fatalf("empty filtered view for query %q still shows the old F hint:\n%s", query, frame)
		}
	}
}

func TestFilterCardKeysToggleAndClear(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.SetGeometry(56, 20, 0)
	m.OpenFilter()

	m.Update(keyMsg('j'))
	if m.facetMode != facetOwner {
		t.Fatalf("facet mode = %v, want owner", m.facetMode)
	}
	m.Update(specialKeyMsg(tea.KeyEnter))
	if !m.facetOpen || m.FilterTitle() != "OWNER" {
		t.Fatalf("owner sheet did not open: %v %q", m.facetOpen, m.FilterTitle())
	}
	m.Update(specialKeyMsg(tea.KeySpace))
	if !m.filter.has(facetOwner, ownerUnclaimed) {
		t.Fatal("space did not toggle the first owner option")
	}
	if !m.FilterActive() {
		t.Fatal("toggling an option did not activate the filter")
	}
	m.Update(keyMsg('x'))
	if m.filter.has(facetOwner, ownerUnclaimed) || m.FilterActive() {
		t.Fatal("x did not clear the owner facet")
	}
	m.Update(specialKeyMsg(tea.KeyEscape))
	if m.facetOpen {
		t.Fatal("escape did not leave the sheet")
	}
	m.Update(specialKeyMsg(tea.KeyEscape))
	if m.FilterOpen() {
		t.Fatal("escape did not close the filter card")
	}
}

func TestFilterExpandsDoneParents(t *testing.T) {
	parent := core.TaskID(1)
	f := filterFixture{now: time.Now(), tasks: []task.Task{
		{ID: 1, Title: "Done phase", Status: task.StatusDone},
		{ID: 2, ParentID: &parent, Title: "Open child", Status: task.StatusUnassigned},
	}}
	m := f.model()
	if len(m.rows) != 1 {
		t.Fatalf("done parent did not start folded: %v", visibleIDs(&m))
	}
	m.filter.toggle(facetStatus, string(task.StatusUnassigned))
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 2 {
		t.Fatalf("filtered rows = %v, want the child visible", got)
	}
}

func TestTileFolioCarriesRealFields(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.SetGeometry(70, 20, 0)
	content := strings.Join(m.Content(), "\n")

	for _, want := range []string{"ACCEPT 1/2", "PARTIAL 60%", "REL-1", "2 SCOPES", "MOVED 36m"} {
		if !strings.Contains(content, want) {
			t.Fatalf("folio row is missing %q:\n%s", want, content)
		}
	}
	if strings.Contains(content, "ACCEPT 0/0") {
		t.Fatalf("folio row invented fields:\n%s", content)
	}
}

func TestCompactTilesAtFloor(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.SetGeometry(56, 8, 0)

	if got := m.tileRows(); got != tileCompactRows {
		t.Fatalf("tile rows = %d, want %d", got, tileCompactRows)
	}
	count, pitch := m.Tiles()
	if count != 2 || pitch != tileCompactRows {
		t.Fatalf("tiles = %d, %d; want 2, %d", count, pitch, tileCompactRows)
	}
	content := strings.Join(m.Content(), "\n")
	if strings.Contains(content, "ACCEPT 1/2") {
		t.Fatalf("compact tile kept the folio row:\n%s", content)
	}
}

func TestClearFiltersOnEscape(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.SetFocus(true)
	m.filter.toggle(facetStatus, string(task.StatusDone))
	m.rebuild()
	m.Update(specialKeyMsg(tea.KeyEscape))
	if m.FilterActive() {
		t.Fatal("escape did not clear the active filters")
	}
}

func keyMsg(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func specialKeyMsg(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func TestFilterPrunesMissingRelease(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.filter.toggle(facetRelease, "REL-1")
	m.rebuild()

	m.SetTasks([]task.Task{{ID: 9, Title: "No release", Status: task.StatusUnassigned}})
	if m.FilterActive() {
		t.Fatalf("filter still names a release the ledger dropped: %+v", m.filter)
	}
	if len(m.rows) != 1 || m.rows[0].Task.ID != 9 {
		t.Fatalf("rows = %v, want the new task", visibleIDs(&m))
	}
}

func TestFilterCombinesWithQuery(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.query = "child"
	m.filter.toggle(facetStatus, string(task.StatusDone))
	m.rebuild()

	if got := visibleIDs(&m); len(got) != 2 || got[1] != 3 {
		t.Fatalf("rows = %v, want the phase and the done child only", got)
	}
	if m.matched != 1 {
		t.Fatalf("matched = %d, want 1", m.matched)
	}
}

func TestFilterListClearAll(t *testing.T) {
	f := newFilterFixture()
	m := f.model()
	m.SetGeometry(56, 20, 0)
	m.OpenFilter()

	m.Update(specialKeyMsg(tea.KeyEnter))
	m.Update(specialKeyMsg(tea.KeySpace))
	if !m.FilterActive() {
		t.Fatal("space on the status sheet did not filter")
	}
	m.Update(specialKeyMsg(tea.KeyEscape))
	m.Update(keyMsg('x'))
	if m.FilterActive() {
		t.Fatal("x on the facet list did not clear every filter")
	}
	if !m.FilterOpen() {
		t.Fatal("x closed the filter card")
	}
}

func TestTileGapYieldsBeforeBlankRows(t *testing.T) {
	f := newFilterFixture()
	tasks := f.tasks
	for i := 0; i < 3; i++ {
		extra := task.Task{ID: core.TaskID(10 + i), Title: "Extra", Status: task.StatusUnassigned}
		tasks = append(tasks, extra)
	}
	m := New(theme.New(false, false), keys.Default(), func() time.Time { return f.now })
	m.SetTasks(tasks)

	// 20 content rows hold four five-row tiles; keeping the gap would show
	// three and leave three blank rows.
	m.SetGeometry(56, 20, 0)
	if count, pitch := m.Tiles(); count != 4 || pitch != tileFolioRows {
		t.Fatalf("20 rows: tiles = %d, %d; want 4, %d", count, pitch, tileFolioRows)
	}

	// 23 rows hold four tiles and a full set of gaps; the rhythm stays.
	m.SetGeometry(56, 23, 0)
	if count, pitch := m.Tiles(); count != 4 || pitch != tileFolioRows+1 {
		t.Fatalf("23 rows: tiles = %d, %d; want 4, %d", count, pitch, tileFolioRows+1)
	}
}

func TestTileSeparatorsKeepOnePitch(t *testing.T) {
	f := newFilterFixture()
	tasks := append([]task.Task{}, f.tasks...)
	for i := range 4 {
		tasks = append(tasks, task.Task{
			ID:     core.TaskID(20 + i),
			Number: core.TaskNumber(20 + i),
			Title:  "Extra",
			Status: task.StatusUnassigned,
		})
	}
	m := New(theme.New(false, false), keys.Default(), func() time.Time { return f.now })
	m.SetLoadState(true, nil)
	m.SetTasks(tasks)

	// 22 content rows hold four five-row tiles and two spare rows. The next
	// record peeks in those rows so no separator grows and the card's bottom
	// edge is met.
	m.SetGeometry(56, 22, 0)
	count, pitch := m.Tiles()
	if count != 4 || pitch != tileFolioRows {
		t.Fatalf("22 rows: tiles = %d, %d; want 4, %d", count, pitch, tileFolioRows)
	}
	slots := m.layout()
	if len(slots) != 5 {
		t.Fatalf("22 rows: slots = %d, want 5", len(slots))
	}
	if !slots[4].Partial {
		t.Fatal("22 rows: the fifth slot is not the peeking record")
	}
	for i := 1; i < len(slots); i++ {
		if pitch := slots[i].Top - slots[i-1].Top; pitch != tileFolioRows {
			t.Fatalf("22 rows: pitch at slot %d = %d, want %d", i, pitch, tileFolioRows)
		}
	}
	lines := m.Content()
	peek := m.rows[slots[4].Index].Task.Number.String()
	if !strings.Contains(lines[20], peek) {
		t.Fatalf("22 rows: peeking tile missing from row 20: %q", lines[20])
	}
	if strings.TrimSpace(lines[21]) == "" {
		t.Fatal("22 rows: peeking tile left its title row empty")
	}
	if strings.TrimSpace(lines[len(lines)-1]) == "" {
		t.Fatalf("22 rows: card bottom is still blank:\n%s", strings.Join(lines, "\n"))
	}

	// 24 rows cover four tiles and a full blank row for every separator; the
	// one remaining row sits below the stack and no next record can peek.
	m.SetGeometry(56, 24, 0)
	slots = m.layout()
	if len(slots) != 4 {
		t.Fatalf("24 rows: slots = %d, want 4", len(slots))
	}
	for i := 1; i < len(slots); i++ {
		if pitch := slots[i].Top - slots[i-1].Top; pitch != tileFolioRows+1 {
			t.Fatalf("24 rows: pitch at slot %d = %d, want %d", i, pitch, tileFolioRows+1)
		}
	}
	if end := slots[len(slots)-1].Top + tileFolioRows; end != 23 {
		t.Fatalf("24 rows: tiles end at row %d, want 23 so one row is left below", end)
	}
}

func TestOverflowingListFillsTheCard(t *testing.T) {
	f := newFilterFixture()
	m := New(theme.New(false, false), keys.Default(), func() time.Time { return f.now })
	m.SetLoadState(true, nil)
	m.SetTasks(f.tasks)

	// Five tasks in 20 content rows: four visible, the stack ends flush.
	m.SetGeometry(56, 20, 0)
	lines := m.Content()
	if strings.TrimSpace(lines[len(lines)-1]) == "" {
		t.Fatalf("overflowing list left the card's bottom row empty:\n%s", strings.Join(lines, "\n"))
	}

	// Three tasks fit: no stretching, the rest of the card stays empty.
	short := New(theme.New(false, false), keys.Default(), func() time.Time { return f.now })
	short.SetLoadState(true, nil)
	short.SetTasks(f.tasks[:3])
	short.SetGeometry(56, 20, 0)
	lines = short.Content()
	if strings.TrimSpace(lines[len(lines)-1]) != "" {
		t.Fatalf("a short list stretched to the card bottom:\n%s", strings.Join(lines, "\n"))
	}
}

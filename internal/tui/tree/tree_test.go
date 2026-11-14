package tree

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

func newTree(tasks []task.Task) Model {
	m := New(theme.New(false, false), keys.Default(), time.Now)
	m.SetTasks(tasks)
	return m
}

func collapseFixture(status task.Status) []task.Task {
	parent := core.TaskID(1)
	return []task.Task{
		{ID: 1, Title: "Parent", Status: status},
		{ID: 2, ParentID: &parent, Title: "Child A", Status: task.StatusUnassigned},
		{ID: 3, ParentID: &parent, Title: "Child B", Status: task.StatusUnassigned},
	}
}

func visibleIDs(m *Model) []core.TaskID {
	ids := make([]core.TaskID, 0, len(m.Rows()))
	for _, r := range m.Rows() {
		ids = append(ids, r.Task.ID)
	}
	return ids
}

func TestDoneParentStartsCollapsed(t *testing.T) {
	m := newTree(collapseFixture(task.StatusDone))
	if len(m.Rows()) != 1 {
		t.Fatalf("rows = %v, want only the done parent", visibleIDs(&m))
	}
	if !m.Collapsed(1) {
		t.Fatal("done parent reports expanded")
	}
}

func TestOpenParentStartsExpanded(t *testing.T) {
	for _, status := range []task.Status{
		task.StatusUnassigned,
		task.StatusInProgress,
		task.StatusAwaitingReview,
		task.StatusBlocked,
		task.StatusCancelled,
	} {
		m := newTree(collapseFixture(status))
		if len(m.Rows()) != 3 {
			t.Fatalf("%s parent rows = %v, want all three", status, visibleIDs(&m))
		}
		if m.Collapsed(1) {
			t.Fatalf("%s parent reports collapsed", status)
		}
	}
}

func TestTaskRowsShowNewestRootsAndSiblingsFirst(t *testing.T) {
	base := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	parent := core.TaskID(2)
	tasks := []task.Task{
		{ID: 1, Title: "Old root", CreatedAt: base},
		{ID: 2, Title: "Parent", CreatedAt: base.Add(time.Hour)},
		{ID: 3, ParentID: &parent, Title: "Older child", CreatedAt: base.Add(2 * time.Hour)},
		{ID: 4, Title: "Newest root", CreatedAt: base.Add(4 * time.Hour)},
		{ID: 5, ParentID: &parent, Title: "Newer child", CreatedAt: base.Add(3 * time.Hour)},
	}

	m := newTree(tasks)
	want := []core.TaskID{4, 2, 5, 3, 1}
	if got := visibleIDs(&m); !slices.Equal(got, want) {
		t.Fatalf("visible task IDs = %v, want newest-first depth-first order %v", got, want)
	}
}

func TestTaskRowsBreakCreationTimeTiesByID(t *testing.T) {
	created := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	m := newTree([]task.Task{
		{ID: 3, Title: "Third", CreatedAt: created},
		{ID: 1, Title: "First", CreatedAt: created},
		{ID: 2, Title: "Second", CreatedAt: created},
	})

	want := []core.TaskID{1, 2, 3}
	if got := visibleIDs(&m); !slices.Equal(got, want) {
		t.Fatalf("visible task IDs = %v, want ID order for tied timestamps %v", got, want)
	}
}

func TestUnfoldDoneParentStaysExpanded(t *testing.T) {
	m := newTree(collapseFixture(task.StatusDone))

	if !m.Unfold() {
		t.Fatal("unfold on a collapsed done parent reported no change")
	}
	if got := visibleIDs(&m); len(got) != 3 {
		t.Fatalf("rows after unfold = %v, want all three", got)
	}

	m.SelectID(1)
	if !m.Toggle() {
		t.Fatal("toggle on the expanded done parent reported no change")
	}
	if got := visibleIDs(&m); len(got) != 1 {
		t.Fatalf("rows after fold = %v, want only the parent", got)
	}

	if !m.Toggle() {
		t.Fatal("toggle on the folded done parent reported no change")
	}
	if got := visibleIDs(&m); len(got) != 3 {
		t.Fatalf("rows after second expand = %v, want all three", got)
	}

	m.SelectID(1)
	if !m.Fold() {
		t.Fatal("fold reported no change after an explicit expand")
	}
	if len(m.Rows()) != 1 {
		t.Fatalf("rows after fold = %v, want only the parent", visibleIDs(&m))
	}
	if !m.Unfold() {
		t.Fatal("unfold reported no change after fold")
	}
	if len(m.Rows()) != 3 {
		t.Fatalf("rows after unfold = %v, want all three", visibleIDs(&m))
	}
}

func TestExpandAncestorsRevealsDoneParent(t *testing.T) {
	m := newTree(collapseFixture(task.StatusDone))
	m.ExpandAncestors(2)
	if len(m.Rows()) != 3 {
		t.Fatalf("rows = %v, want the done parent expanded", visibleIDs(&m))
	}
}

func TestSearchExpandsDoneParent(t *testing.T) {
	m := newTree(collapseFixture(task.StatusDone))
	m.query = "Child A"
	m.rebuild()
	if got := visibleIDs(&m); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("rows while searching = %v, want the parent and the match", got)
	}
}

func TestDisclosureCaretOnlyAppearsWhenTreeCanCollapse(t *testing.T) {
	f := newFilterFixture()
	cases := []struct {
		name   string
		change func(*Model)
		want   bool
	}{
		{name: "unfiltered", want: true},
		{name: "search editing", change: func(m *Model) { m.StartSearch() }},
		{name: "search results", change: func(m *Model) {
			m.query = "Active child"
			m.rebuild()
		}},
		{name: "facet results", change: func(m *Model) {
			m.filter.toggle(facetStatus, string(task.StatusInProgress))
			m.rebuild()
		}},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			m := f.model()
			m.SetGeometry(56, 16, 0)
			if tt.change != nil {
				tt.change(&m)
			}
			frame := strings.Join(m.Content(), "\n")
			if got := strings.Contains(frame, "▾"); got != tt.want {
				t.Fatalf("expanded-parent disclosure visible = %v, want %v:\n%s", got, tt.want, frame)
			}
		})
	}
}

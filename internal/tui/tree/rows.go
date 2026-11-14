package tree

import (
	"cmp"
	"slices"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// flatten returns the visible rows of the task tree in depth-first order. Roots
// are tasks without a parent, and tasks whose parent is absent from tasks are
// treated as roots so no task is ever dropped. A nil collapsed keeps every
// parent expanded.
func flatten(tasks []task.Task, collapsed func(task.Task) bool) []Row {
	known := make(map[core.TaskID]bool, len(tasks))
	for _, t := range tasks {
		known[t.ID] = true
	}

	children := make(map[core.TaskID][]task.Task, len(tasks))
	var roots []task.Task
	for _, t := range tasks {
		if t.ParentID != nil && known[*t.ParentID] {
			children[*t.ParentID] = append(children[*t.ParentID], t)
			continue
		}
		roots = append(roots, t)
	}

	newestFirst := func(a, b task.Task) int {
		if byCreated := b.CreatedAt.Compare(a.CreatedAt); byCreated != 0 {
			return byCreated
		}
		return cmp.Compare(a.ID, b.ID)
	}
	slices.SortFunc(roots, newestFirst)
	for id := range children {
		slices.SortFunc(children[id], newestFirst)
	}

	rows := make([]Row, 0, len(tasks))
	var walk func(t task.Task, depth int)
	walk = func(t task.Task, depth int) {
		kids := children[t.ID]
		rows = append(rows, Row{Task: t, Depth: depth, HasChildren: len(kids) > 0})
		if collapsed != nil && collapsed(t) {
			return
		}
		for _, kid := range kids {
			walk(kid, depth+1)
		}
	}
	for _, root := range roots {
		walk(root, 0)
	}
	return rows
}

// selectRow returns the index of the row with the given task ID. When the task
// is absent it falls back to fallback, clamped into range. It returns -1 for an
// empty row slice.
func selectRow(rows []Row, id core.TaskID, fallback int) int {
	if len(rows) == 0 {
		return -1
	}
	for i, r := range rows {
		if r.Task.ID == id {
			return i
		}
	}
	return clamp(fallback, 0, len(rows)-1)
}

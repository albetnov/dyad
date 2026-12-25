package app

import (
	"sort"
	"strings"

	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
)

// sortNewestFirst orders sibling tasks newest first by updated_at, then
// created_at, then canonical ID (all descending where applicable), so the
// most recently moved or created work surfaces first in every list.
func sortNewestFirst(tasks []Task) {
	sort.SliceStable(tasks, func(i, j int) bool {
		a, b := tasks[i].Document, tasks[j].Document
		if au, bu := fieldStr(a, "updated_at"), fieldStr(b, "updated_at"); au != bu {
			return au > bu
		}
		if ac, bc := fieldStr(a, "created_at"), fieldStr(b, "created_at"); ac != bc {
			return ac > bc
		}
		return a.ID > b.ID
	})
}

func fieldStr(doc document.Document, key string) string {
	value, _ := doc.Fields[key].(string)
	return value
}

// Tasks derives the task view list from Data: documents joined with
// readiness, live leases, and current digests, ordered as a depth-first
// tree newest-first among siblings (missing parents promote to roots).
// collapsed marks branches the caller has folded; nil means nothing is
// folded.
func Tasks(data Data, collapsed map[string]bool) []Task {
	readiness := make(map[string]coordination.TaskReadiness)
	if data.Readiness != nil {
		for _, item := range data.Readiness.Tasks {
			readiness[item.ID] = item
		}
	}
	leases := make(map[string]coordination.Lease, len(data.Leases))
	for _, lease := range data.Leases {
		leases[lease.TaskID] = lease
	}
	digests := make(map[string]string, len(data.Snapshot.Files))
	for _, file := range data.Snapshot.Files {
		if file.Document.ID != "" {
			digests[file.Document.ID] = file.Digest
		}
	}
	tasks := make([]Task, 0)
	byID := make(map[string]Task)
	for _, doc := range data.Snapshot.Documents {
		if doc.Kind != document.KindTask {
			continue
		}
		status, _ := doc.Fields["status"].(string)
		parentID, _ := doc.Fields["parent_id"].(string)
		item := Task{Document: doc, Status: status, ParentID: parentID}
		if current, ok := readiness[doc.ID]; ok {
			item.Ready = current.Ready
			item.ClaimStale = current.ClaimStale
			item.Reasons = current.Reasons
		}
		if lease, ok := leases[doc.ID]; ok {
			leaseCopy := lease
			item.Lease = &leaseCopy
			item.RevisionChanged = digests[doc.ID] != "" && digests[doc.ID] != lease.TaskDigest
		}
		tasks = append(tasks, item)
		byID[doc.ID] = item
	}
	children := make(map[string][]Task)
	roots := make([]Task, 0, len(tasks))
	for _, task := range tasks {
		if task.ParentID != "" {
			if _, exists := byID[task.ParentID]; exists {
				children[task.ParentID] = append(children[task.ParentID], task)
				continue
			}
		}
		roots = append(roots, task)
	}
	// Newest first among siblings: updated_at is bumped by every guarded
	// lifecycle transition (coordination.updateTaskFields). Filesystem-only
	// edits (progress notes, criteria flips) do not bump it, so a task whose
	// only recent change is a body edit may not rise — created_at is the
	// documented fallback, then canonical ID for a stable tiebreak.
	sortNewestFirst(roots)
	for parent := range children {
		sortNewestFirst(children[parent])
	}
	ordered := make([]Task, 0, len(tasks))
	visited := make(map[string]bool, len(tasks))
	var visit func(Task, []bool, bool)
	visit = func(task Task, ancestors []bool, last bool) {
		if visited[task.Document.ID] {
			return
		}
		visited[task.Document.ID] = true
		task.Depth = len(ancestors)
		task.TreePrefix = treePrefix(ancestors, last)
		task.HasChildren = len(children[task.Document.ID]) > 0
		task.Collapsed = collapsed[task.Document.ID]
		ordered = append(ordered, task)
		for i, child := range children[task.Document.ID] {
			nextAncestors := append(append([]bool(nil), ancestors...), i < len(children[task.Document.ID])-1)
			visit(child, nextAncestors, i == len(children[task.Document.ID])-1)
		}
	}
	for i, task := range roots {
		visit(task, nil, i == len(roots)-1)
	}
	for _, task := range tasks {
		if !visited[task.Document.ID] {
			visit(task, nil, true)
		}
	}
	return ordered
}

func treePrefix(ancestors []bool, last bool) string {
	if len(ancestors) == 0 {
		return ""
	}
	var prefix strings.Builder
	for _, hasFollowingSibling := range ancestors[:len(ancestors)-1] {
		if hasFollowingSibling {
			prefix.WriteString("│  ")
		} else {
			prefix.WriteString("   ")
		}
	}
	if last {
		prefix.WriteString("└─ ")
	} else {
		prefix.WriteString("├─ ")
	}
	return prefix.String()
}

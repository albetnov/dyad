// Package app composes the workspace, index, and coordination services
// behind the shared interactive backend used by Dyad's human-facing
// front-ends (the TUI and the desktop GUI). Front-ends own presentation
// only; every read and guarded write flows through here into the same
// domain services the CLI uses.
package app

import (
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"github.com/albetnov/dyad/internal/workspace"
)

// Data is one current view of the authoritative workspace plus derived local
// metadata. Coordinator and index failures are retained as diagnostics so the
// rest of the workspace remains readable.
type Data struct {
	Snapshot       workspace.Snapshot
	Readiness      *coordination.Readiness
	Leases         []coordination.Lease
	Index          *index.State
	CoordinatorErr *coordination.Failure
	IndexErr       string
}

// Action identifies a guarded task operation requested by a front-end.
type Action string

const (
	ActionClaim          Action = "claim"
	ActionHeartbeat      Action = "heartbeat"
	ActionAcceptRevision Action = "accept-revision"
	ActionRelease        Action = "release"
	ActionComplete       Action = "complete"
	ActionReview         Action = "review"
	ActionBlock          Action = "block"
	ActionCancel         Action = "cancel"
	ActionReopen         Action = "reopen"
	ActionRecoverTask    Action = "recover"
)

// Task is the current document and readiness view used by task screens.
type Task struct {
	Document        document.Document
	Status          string
	ParentID        string
	TreePrefix      string
	Depth           int
	HasChildren     bool
	Collapsed       bool
	Ready           bool
	ClaimStale      bool
	RevisionChanged bool
	Reasons         []string
	Lease           *coordination.Lease
}

// AvailableActions returns the guarded actions valid for a task's current
// claim and revision state, in display order. It is the single definition
// every front-end shares, so a state means the same affordances in the TUI
// and the GUI.
func AvailableActions(task Task) []Action {
	var actions []Action
	add := func(action Action) { actions = append(actions, action) }
	switch {
	case task.Lease != nil && task.ClaimStale:
		add(ActionRecoverTask)
	case task.Lease != nil:
		add(ActionHeartbeat)
		if task.RevisionChanged {
			add(ActionAcceptRevision)
		} else {
			add(ActionRelease)
			if task.Status == "in_progress" || task.Status == "awaiting_review" {
				add(ActionReview)
				add(ActionBlock)
				add(ActionComplete)
				add(ActionCancel)
			}
		}
	case task.Ready || task.Status == "awaiting_review":
		add(ActionClaim)
	case task.Status == "done" || task.Status == "cancelled":
		add(ActionReopen)
	}
	return actions
}

// ActionLabel returns the short human label for a guarded action.
func ActionLabel(action Action) string {
	switch action {
	case ActionClaim:
		return "Claim"
	case ActionHeartbeat:
		return "Heartbeat"
	case ActionAcceptRevision:
		return "Accept revision"
	case ActionRelease:
		return "Release"
	case ActionComplete:
		return "Complete"
	case ActionReview:
		return "Review"
	case ActionBlock:
		return "Block"
	case ActionCancel:
		return "Cancel"
	case ActionReopen:
		return "Reopen"
	case ActionRecoverTask:
		return "Recover"
	default:
		return string(action)
	}
}

// NeedsConfirmation reports whether a front-end should confirm an action
// before running it, matching the TUI's confirmation set.
func NeedsConfirmation(action Action) bool {
	switch action {
	case ActionComplete, ActionBlock, ActionCancel, ActionReopen,
		ActionAcceptRevision, ActionRecoverTask, ActionReview:
		return true
	default:
		return false
	}
}

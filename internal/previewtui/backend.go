// Package previewtui provides the human-facing terminal interface for new Dyad.
package previewtui

import (
	"context"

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

// Action identifies a guarded task operation requested by the TUI.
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

// Backend is the adapter boundary between the TUI and new Dyad services.
// Implementations perform all blocking work outside Bubble Tea's Update.
type Backend interface {
	Load(context.Context) (Data, error)
	InitWorkspace(context.Context) error
	Search(context.Context, string) (index.SearchResult, error)
	Act(context.Context, Action, string) error
	BootstrapCoordinator(context.Context) error
	RecoverCoordinator(context.Context) error
}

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

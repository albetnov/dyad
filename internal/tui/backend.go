// Package tui provides the human-facing terminal interface for new Dyad.
package tui

import (
	"context"

	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/index"
)

// Data is one current view of the authoritative workspace plus derived local
// metadata. It is defined by internal/app so every front-end shares it.
type Data = app.Data

// Action identifies a guarded task operation requested by the TUI.
type Action = app.Action

const (
	ActionClaim          = app.ActionClaim
	ActionHeartbeat      = app.ActionHeartbeat
	ActionAcceptRevision = app.ActionAcceptRevision
	ActionRelease        = app.ActionRelease
	ActionComplete       = app.ActionComplete
	ActionReview         = app.ActionReview
	ActionBlock          = app.ActionBlock
	ActionCancel         = app.ActionCancel
	ActionReopen         = app.ActionReopen
	ActionRecoverTask    = app.ActionRecoverTask
)

// Backend is the adapter boundary between the TUI and new Dyad services.
// Implementations perform all blocking work outside Bubble Tea's Update.
// internal/app.Backend is the production implementation shared with the GUI.
type Backend interface {
	Load(context.Context) (Data, error)
	InitWorkspace(context.Context) error
	Search(context.Context, string) (index.SearchResult, error)
	Act(context.Context, Action, string) error
	BootstrapCoordinator(context.Context) error
	RecoverCoordinator(context.Context) error
}

// Task is the current document and readiness view used by task screens.
type Task = app.Task

package app

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/albetnov/dyad/internal/coordination"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	"github.com/albetnov/dyad/internal/index"
	indexsqlite "github.com/albetnov/dyad/internal/index/sqlite"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
)

// NewIndexService opens the disposable per-worktree index for the
// repository containing start. The caller closes the returned store.
func NewIndexService(ctx context.Context, git workspace.Git, start string) (*index.Service, *indexsqlite.Store, error) {
	root, err := git.TopLevel(ctx, start)
	if err != nil {
		return nil, nil, fmt.Errorf("discover Git repository: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve repository root: %w", err)
	}
	store, err := indexsqlite.Open(ctx, root)
	if err != nil {
		return nil, nil, fmt.Errorf("open new Dyad index: %w", err)
	}
	return index.NewService(workspace.NewService(git), store), store, nil
}

// CoordinationHandle bundles an opened local coordinator: its service, the
// store backing it, and this worktree's identity. The caller closes Store.
type CoordinationHandle struct {
	Service  *coordination.Service
	Store    *coordsqlite.Store
	Identity coordination.LocalIdentity
	Root     string
}

// OpenCoordination opens the local coordinator for the repository
// containing start without creating one.
func OpenCoordination(ctx context.Context, git workspace.Git, start string) (*CoordinationHandle, error) {
	gitDirs, ok := git.(coordination.GitDirectories)
	if !ok {
		return nil, fmt.Errorf("Git adapter does not expose local coordinator identity paths")
	}
	root, err := GitRoot(ctx, git, start)
	if err != nil {
		return nil, err
	}
	stateRoot, err := coordination.StateRoot()
	if err != nil {
		return nil, err
	}
	store, identity, err := coordsqlite.OpenLocal(ctx, gitDirs, root, stateRoot)
	if err != nil {
		return nil, err
	}
	return &CoordinationHandle{Service: coordination.NewService(workspace.NewService(git), store), Store: store, Identity: identity, Root: root}, nil
}

// GitRoot resolves the repository top level for start, defaulting an empty
// start to the current directory.
func GitRoot(ctx context.Context, git workspace.Git, start string) (string, error) {
	if start == "" {
		start = "."
	}
	root, err := git.TopLevel(ctx, start)
	if err != nil {
		return "", fmt.Errorf("discover Git repository: %w", err)
	}
	return root, nil
}

// NewSessionID generates a local session identity for lease claims.
func NewSessionID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("generate local session ID: %w", err)
	}
	return id.String(), nil
}

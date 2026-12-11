package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/albetnov/dyad/internal/coordination"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"github.com/albetnov/dyad/internal/workspace"
)

// Backend is the shared interactive backend: it implements the load,
// search, and guarded-action operations every human-facing front-end
// needs, over the workspace, index, and coordination services. It holds
// no presentation state; callers keep their own view of returned Data.
type Backend struct {
	Git     workspace.Git
	Start   string
	Session string
}

// NewBackend creates a Backend for the repository containing start, using
// session as the local claim identity.
func NewBackend(git workspace.Git, start, session string) *Backend {
	if start == "" {
		start = "."
	}
	return &Backend{Git: git, Start: start, Session: session}
}

// Load reads the current workspace snapshot plus index and coordination
// state. Coordinator and index failures are returned inside Data as
// diagnostics so the workspace itself stays readable.
func (b *Backend) Load(ctx context.Context) (Data, error) {
	scanner := workspace.NewService(b.Git)
	snapshot, err := scanner.Read(ctx, b.Start)
	if err != nil {
		return Data{}, err
	}
	data := Data{Snapshot: snapshot}
	if service, store, err := NewIndexService(ctx, b.Git, b.Start); err != nil {
		data.IndexErr = err.Error()
	} else {
		state, statusErr := service.Status(ctx, b.Start)
		data.Index = &state
		if statusErr != nil {
			data.IndexErr = statusErr.Error()
		}
		_ = store.Close()
	}
	handle, err := OpenCoordination(ctx, b.Git, b.Start)
	if err != nil {
		failure := coordination.DescribeFailure(err)
		data.CoordinatorErr = &failure
		return data, nil
	}
	defer handle.Store.Close()
	readiness, err := handle.Service.Readiness(ctx, b.Start)
	if err != nil {
		failure := coordination.DescribeFailure(err)
		data.CoordinatorErr = &failure
		return data, nil
	}
	data.Readiness = &readiness
	leases, err := handle.Store.Leases(ctx)
	if err != nil {
		failure := coordination.DescribeFailure(err)
		data.CoordinatorErr = &failure
		data.Readiness = nil
		return data, nil
	}
	for _, lease := range leases {
		data.Leases = append(data.Leases, lease)
	}
	sort.Slice(data.Leases, func(i, j int) bool { return data.Leases[i].TaskID < data.Leases[j].TaskID })
	return data, nil
}

// InitWorkspace creates the workspace files for the backend's repository
// without overwriting existing files.
func (b *Backend) InitWorkspace(ctx context.Context) error {
	_, err := workspace.NewService(b.Git).Init(ctx, b.Start, false)
	return err
}

// Search runs a workspace search through the disposable index.
func (b *Backend) Search(ctx context.Context, query string) (index.SearchResult, error) {
	service, store, err := NewIndexService(ctx, b.Git, b.Start)
	if err != nil {
		return index.SearchResult{}, err
	}
	defer store.Close()
	return service.Search(ctx, b.Start, query, 30)
}

// Act applies one guarded task operation through the coordination service,
// re-reading the live lease and task digest before any write.
func (b *Backend) Act(ctx context.Context, action Action, taskID string) error {
	handle, err := OpenCoordination(ctx, b.Git, b.Start)
	if err != nil {
		return err
	}
	defer handle.Store.Close()
	lease, hasLease, err := handle.Store.Lease(ctx, taskID)
	if err != nil {
		return err
	}
	service := handle.Service
	switch action {
	case ActionClaim:
		_, err = service.Claim(ctx, b.Start, taskID, handle.Identity.WorktreeID, b.Session, coordination.DefaultLeaseTTL)
	case ActionHeartbeat:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Heartbeat(ctx, b.Start, taskID, lease.LeaseID, coordination.DefaultLeaseTTL)
	case ActionAcceptRevision:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		digest, digestErr := b.currentTaskDigest(ctx, taskID)
		if digestErr != nil {
			return digestErr
		}
		_, err = service.AcceptRevision(ctx, b.Start, taskID, lease.LeaseID, digest, coordination.DefaultLeaseTTL)
	case ActionRelease:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Release(ctx, b.Start, taskID, lease.LeaseID)
	case ActionComplete:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.Start, taskID, lease.LeaseID, "done")
	case ActionReview:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.Start, taskID, lease.LeaseID, "awaiting_review")
	case ActionBlock:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.Start, taskID, lease.LeaseID, "blocked")
	case ActionCancel:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.Start, taskID, lease.LeaseID, "cancelled")
	case ActionReopen:
		digest, digestErr := b.currentTaskDigest(ctx, taskID)
		if digestErr != nil {
			return digestErr
		}
		_, err = service.Reopen(ctx, b.Start, taskID, digest)
	case ActionRecoverTask:
		err = service.Recover(ctx, b.Start, taskID, true, coordination.WithCallerWorktree(handle.Identity.WorktreeID))
	default:
		return fmt.Errorf("unsupported task action %q", action)
	}
	return err
}

func (b *Backend) currentTaskDigest(ctx context.Context, taskID string) (string, error) {
	snapshot, err := workspace.NewService(b.Git).Read(ctx, b.Start)
	if err != nil {
		return "", err
	}
	for _, doc := range snapshot.Documents {
		if doc.ID != taskID || doc.Kind != document.KindTask {
			continue
		}
		for _, file := range snapshot.Files {
			if file.Path == doc.Path {
				return file.Digest, nil
			}
		}
	}
	return "", coordination.ErrInvalidTask
}

// BootstrapCoordinator initializes local coordinator state after the
// operator confirms no prior worker remains.
func (b *Backend) BootstrapCoordinator(ctx context.Context) error {
	gitDirs, ok := any(b.Git).(coordination.GitDirectories)
	if !ok {
		return errors.New("Git adapter does not expose coordinator identity paths")
	}
	root, err := GitRoot(ctx, b.Git, b.Start)
	if err != nil {
		return err
	}
	stateRoot, err := coordination.StateRoot()
	if err != nil {
		return err
	}
	store, _, err := coordsqlite.BootstrapLocal(ctx, gitDirs, root, stateRoot, func() bool { return true })
	if err == nil {
		_ = store.Close()
	}
	return err
}

// RecoverCoordinator rebuilds missing or corrupt local coordinator state
// after the operator confirms no prior worker remains.
func (b *Backend) RecoverCoordinator(ctx context.Context) error {
	gitDirs, ok := any(b.Git).(coordination.GitDirectories)
	if !ok {
		return errors.New("Git adapter does not expose coordinator identity paths")
	}
	root, err := GitRoot(ctx, b.Git, b.Start)
	if err != nil {
		return err
	}
	stateRoot, err := coordination.StateRoot()
	if err != nil {
		return err
	}
	store, _, err := coordsqlite.RecoverLocal(ctx, gitDirs, root, stateRoot, func() bool { return true })
	if err == nil {
		_ = store.Close()
	}
	return err
}

// HeartbeatSessionLeases renews every live lease this backend's session
// owns. It is best-effort by design: leases whose files moved on since
// claiming are skipped, never silently rebound, so long-lived front-ends
// can call it on a timer without masking external edits.
func (b *Backend) HeartbeatSessionLeases(ctx context.Context) error {
	handle, err := OpenCoordination(ctx, b.Git, b.Start)
	if err != nil {
		return err
	}
	defer handle.Store.Close()
	leases, err := handle.Store.Leases(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, lease := range leases {
		if lease.SessionID != b.Session || lease.Stale(now) {
			continue
		}
		_, _ = handle.Service.Heartbeat(ctx, b.Start, lease.TaskID, lease.LeaseID, coordination.DefaultLeaseTTL)
	}
	return nil
}

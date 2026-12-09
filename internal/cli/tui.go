package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/albetnov/dyad/internal/coordination"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"github.com/albetnov/dyad/internal/tui"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

type tuiBackend struct {
	git     gitCLI
	start   string
	session string
}

func newTUICommand(git gitCLI, out, errOut io.Writer) *cobra.Command {
	var start string
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Open the new Dyad workspace interface",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if start == "" {
				start = "."
			}
			session, err := newSessionID()
			if err != nil {
				return fmt.Errorf("create TUI session identity: %w", err)
			}
			backend := tuiBackend{git: git, start: start, session: session}
			return tui.Run(cmd.Context(), backend, cmd.InOrStdin(), out, tui.Options{Color: os.Getenv("NO_COLOR") == ""})
		},
	}
	cmd.Flags().StringVar(&start, "path", ".", "repository path to open")
	cmd.SetErr(errOut)
	return cmd
}

func (b tuiBackend) Load(ctx context.Context) (tui.Data, error) {
	scanner := workspace.NewService(b.git)
	snapshot, err := scanner.Read(ctx, b.start)
	if err != nil {
		return tui.Data{}, err
	}
	data := tui.Data{Snapshot: snapshot}
	if service, store, err := newIndexService(ctx, b.git, b.start); err != nil {
		data.IndexErr = err.Error()
	} else {
		state, statusErr := service.Status(ctx, b.start)
		data.Index = &state
		if statusErr != nil {
			data.IndexErr = statusErr.Error()
		}
		_ = store.Close()
	}
	handle, err := openCoordination(ctx, b.git, b.start)
	if err != nil {
		failure := coordination.DescribeFailure(err)
		data.CoordinatorErr = &failure
		return data, nil
	}
	defer handle.store.Close()
	readiness, err := handle.service.Readiness(ctx, b.start)
	if err != nil {
		failure := coordination.DescribeFailure(err)
		data.CoordinatorErr = &failure
		return data, nil
	}
	data.Readiness = &readiness
	leases, err := handle.store.Leases(ctx)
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

func (b tuiBackend) InitWorkspace(ctx context.Context) error {
	_, err := workspace.NewService(b.git).Init(ctx, b.start, false)
	return err
}

func (b tuiBackend) Search(ctx context.Context, query string) (index.SearchResult, error) {
	service, store, err := newIndexService(ctx, b.git, b.start)
	if err != nil {
		return index.SearchResult{}, err
	}
	defer store.Close()
	return service.Search(ctx, b.start, query, 30)
}

func (b tuiBackend) Act(ctx context.Context, action tui.Action, taskID string) error {
	handle, err := openCoordination(ctx, b.git, b.start)
	if err != nil {
		return err
	}
	defer handle.store.Close()
	lease, hasLease, err := handle.store.Lease(ctx, taskID)
	if err != nil {
		return err
	}
	service := handle.service
	switch action {
	case tui.ActionClaim:
		_, err = service.Claim(ctx, b.start, taskID, handle.identity.WorktreeID, b.session, coordination.DefaultLeaseTTL)
	case tui.ActionHeartbeat:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Heartbeat(ctx, b.start, taskID, lease.LeaseID, coordination.DefaultLeaseTTL)
	case tui.ActionAcceptRevision:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		digest, digestErr := b.currentTaskDigest(ctx, taskID)
		if digestErr != nil {
			return digestErr
		}
		_, err = service.AcceptRevision(ctx, b.start, taskID, lease.LeaseID, digest, coordination.DefaultLeaseTTL)
	case tui.ActionRelease:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Release(ctx, b.start, taskID, lease.LeaseID)
	case tui.ActionComplete:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.start, taskID, lease.LeaseID, "done")
	case tui.ActionReview:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.start, taskID, lease.LeaseID, "awaiting_review")
	case tui.ActionBlock:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.start, taskID, lease.LeaseID, "blocked")
	case tui.ActionCancel:
		if !hasLease {
			return coordination.ErrLeaseRequired
		}
		_, err = service.Transition(ctx, b.start, taskID, lease.LeaseID, "cancelled")
	case tui.ActionReopen:
		digest, digestErr := b.currentTaskDigest(ctx, taskID)
		if digestErr != nil {
			return digestErr
		}
		_, err = service.Reopen(ctx, b.start, taskID, digest)
	case tui.ActionRecoverTask:
		err = service.Recover(ctx, b.start, taskID, true)
	default:
		return fmt.Errorf("unsupported TUI task action %q", action)
	}
	return err
}

func (b tuiBackend) currentTaskDigest(ctx context.Context, taskID string) (string, error) {
	snapshot, err := workspace.NewService(b.git).Read(ctx, b.start)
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

func (b tuiBackend) BootstrapCoordinator(ctx context.Context) error {
	gitDirs, ok := any(b.git).(coordination.GitDirectories)
	if !ok {
		return errors.New("Git adapter does not expose coordinator identity paths")
	}
	root, err := gitRoot(ctx, b.git, b.start)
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

func (b tuiBackend) RecoverCoordinator(ctx context.Context) error {
	gitDirs, ok := any(b.git).(coordination.GitDirectories)
	if !ok {
		return errors.New("Git adapter does not expose coordinator identity paths")
	}
	root, err := gitRoot(ctx, b.git, b.start)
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

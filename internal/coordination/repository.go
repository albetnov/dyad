package coordination

import (
	"context"
	"errors"
	"time"
)

var (
	ErrConflict                = errors.New("coordination conflict")
	ErrUnavailable             = errors.New("coordination state unavailable")
	ErrBootstrapNeeded         = errors.New("coordinator bootstrap required")
	ErrLeaseRequired           = errors.New("valid task lease required")
	ErrInvalidTask             = errors.New("task is invalid or unavailable")
	ErrNotReady                = errors.New("task is not ready")
	ErrTransition              = errors.New("task lifecycle transition is not allowed")
	ErrIdentityConflict        = errors.New("local coordination identity conflict")
	ErrAcknowledgementRequired = errors.New("explicit operator acknowledgement required")
)

// GitDirectories resolves the per-worktree and shared Git administration
// directories without persisting repository paths in tracked documents.
type GitDirectories interface {
	GitDir(context.Context, string) (string, error)
	GitCommonDir(context.Context, string) (string, error)
}

// LocalIdentity separates one same-machine clone coordination domain from
// each linked worktree participating in it.
type LocalIdentity struct {
	CoordinatorID string `json:"coordinator_id"`
	WorktreeID    string `json:"worktree_id"`
	GitDir        string `json:"-"`
	CommonDir     string `json:"-"`
}

// Operation records a guarded task-document replacement before it touches the
// authoritative file. Effect is applied only after restart reconciliation
// proves that the target contains NewDigest.
type Operation struct {
	ID                    string
	TaskID                string
	Path                  string
	BaseDigest            string
	NewDigest             string
	ExpectedLeaseID       string
	AllowRevisionMismatch bool
	NoFileWrite           bool
	LeaseAfter            *Lease
	DeleteLeaseAfter      bool
	CreatedAt             time.Time
}

// Repository is the operational-state port consumed by coordination.Service.
// Implementations must make each method atomic across local processes.
type Repository interface {
	Leases(context.Context) (map[string]Lease, error)
	Lease(context.Context, string) (Lease, bool, error)
	BeginOperation(context.Context, Operation) error
	CommitOperation(context.Context, string) error
	AbortOperation(context.Context, string) error
	PendingOperations(context.Context) ([]Operation, error)
	Heartbeat(context.Context, string, string, time.Time, time.Time) (Lease, error)
	ReleaseLease(context.Context, string) error
	Transfer(context.Context, string, string, string, string, string, time.Time, time.Duration) (Lease, error)
}

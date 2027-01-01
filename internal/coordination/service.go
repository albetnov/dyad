package coordination

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/pathscope"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
)

// DefaultLeaseTTL is the renewal window used by claim operations. It is
// deliberately wider than an agent turn or a human review round-trip;
// stale detection still happens at expiry, and same-worktree callers can
// reclaim immediately via RecoverOption.
const DefaultLeaseTTL = 30 * time.Minute

// RevisionOption adjusts how Heartbeat, Release, and Transition treat a
// task file whose digest moved since the lease was claimed.
type RevisionOption func(*revisionOptions)

type revisionOptions struct {
	acceptRevision bool
}

// WithAcceptRevision lets the operation rebind the lease to the current
// task revision (journaled) instead of failing with a digest conflict.
// It is the explicit "I reviewed the current file" attestation an agent
// makes after its own edits — for example flipping acceptance criteria
// before completing. Without it, digest mismatches remain conflicts.
func WithAcceptRevision() RevisionOption {
	return func(o *revisionOptions) { o.acceptRevision = true }
}

// RecoverOption adjusts Recover's expiry gate.
type RecoverOption func(*recoverOptions)

type recoverOptions struct {
	callerWorktree string
}

// WithCallerWorktree enables same-worktree self-reclaim: when the caller's
// worktree is the lease's own worktree, Recover may reclaim a live lease
// (still requiring acknowledgement). Foreign leases keep the expiry gate.
func WithCallerWorktree(worktreeID string) RecoverOption {
	return func(o *recoverOptions) { o.callerWorktree = worktreeID }
}

func digestConflict(claimed, current string) error {
	return fmt.Errorf("%w: task revision changed since claim (claimed %s, current %s)", ErrConflict, shortDigest(claimed), shortDigest(current))
}

func shortDigest(digest string) string {
	if len(digest) > 12 {
		return digest[:12]
	}
	return digest
}

// WorkspaceReader is the current-filesystem boundary used by coordination.
type WorkspaceReader interface {
	Read(context.Context, string) (workspace.Snapshot, error)
}

// Service implements readiness, local task ownership, and guarded lifecycle
// mutations over the authoritative workspace documents.
type Service struct {
	workspace  WorkspaceReader
	repository Repository
	now        func() time.Time
	newID      func() (string, error)
}

// NewService constructs a service with a UTC clock and UUIDv7 operation IDs.
func NewService(source WorkspaceReader, repository Repository) *Service {
	return &Service{
		workspace:  source,
		repository: repository,
		now:        func() time.Time { return time.Now().UTC() },
		newID: func() (string, error) {
			id, err := uuid.NewV7()
			return id.String(), err
		},
	}
}

// Readiness scans current workspace documents and combines them with local
// lease state. It never trusts an older index result.
func (s *Service) Readiness(ctx context.Context, start string) (Readiness, error) {
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return Readiness{}, err
	}
	leases, err := s.repository.Leases(ctx)
	if err != nil {
		return Readiness{}, fmt.Errorf("load coordinator leases: %w", err)
	}
	return ComputeReadiness(snapshot, leases, s.now()), nil
}

// Claim acquires a task lease. Claiming an unassigned task performs a
// journaled unassigned-to-in_progress document update. An awaiting_review task
// can also be claimed for the optional review workflow without changing its
// status.
func (s *Service) Claim(ctx context.Context, start, taskID, worktreeID, sessionID string, ttl time.Duration) (Lease, error) {
	if worktreeID == "" || sessionID == "" {
		return Lease{}, fmt.Errorf("worktree and session identities are required")
	}
	if ttl <= 0 {
		ttl = DefaultLeaseTTL
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return Lease{}, err
	}
	if !snapshot.Report.Valid {
		return Lease{}, validationError(snapshot.Report.Diagnostics)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return Lease{}, err
	}
	status, _ := doc.Fields["status"].(string)
	if status == "unassigned" {
		leases, err := s.repository.Leases(ctx)
		if err != nil {
			return Lease{}, fmt.Errorf("load coordinator leases: %w", err)
		}
		readiness := ComputeReadiness(snapshot, leases, s.now())
		item := taskReadiness(readiness.Tasks, taskID)
		if item == nil || !item.Ready {
			reasons := "task is not eligible for a claim"
			if item != nil && len(item.Reasons) > 0 {
				reasons = strings.Join(item.Reasons, "; ")
			}
			return Lease{}, fmt.Errorf("%w: %s", ErrNotReady, reasons)
		}
		now := s.now()
		leaseID, err := s.newID()
		if err != nil {
			return Lease{}, fmt.Errorf("generate task lease ID: %w", err)
		}
		opID, err := s.newID()
		if err != nil {
			return Lease{}, fmt.Errorf("generate guarded operation ID: %w", err)
		}
		raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
		if err != nil {
			return Lease{}, err
		}
		if digest != file.Digest {
			return Lease{}, ErrConflict
		}
		updated, err := updateTaskFields(doc.Path, raw, "in_progress", now)
		if err != nil {
			return Lease{}, err
		}
		newDigest := digestBytes(updated)
		lease := Lease{TaskID: taskID, LeaseID: leaseID, WorktreeID: worktreeID, SessionID: sessionID,
			TaskDigest: newDigest, AcquiredAt: now, Heartbeat: now, ExpiresAt: now.Add(ttl)}
		operation := Operation{ID: opID, TaskID: taskID, Path: doc.Path, BaseDigest: digest, NewDigest: newDigest, LeaseAfter: &lease, CreatedAt: now}
		if err := s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated); err != nil {
			return Lease{}, err
		}
		return lease, nil
	}
	if status == "awaiting_review" {
		if !dependenciesDone(snapshot, doc) {
			return Lease{}, fmt.Errorf("%w: dependencies are not complete", ErrNotReady)
		}
		now := s.now()
		leaseID, err := s.newID()
		if err != nil {
			return Lease{}, fmt.Errorf("generate task lease ID: %w", err)
		}
		opID, err := s.newID()
		if err != nil {
			return Lease{}, fmt.Errorf("generate guarded operation ID: %w", err)
		}
		lease := Lease{TaskID: taskID, LeaseID: leaseID, WorktreeID: worktreeID, SessionID: sessionID,
			TaskDigest: file.Digest, AcquiredAt: now, Heartbeat: now, ExpiresAt: now.Add(ttl)}
		operation := Operation{ID: opID, TaskID: taskID, Path: doc.Path, BaseDigest: file.Digest, NewDigest: file.Digest, NoFileWrite: true, LeaseAfter: &lease, CreatedAt: now}
		if err := s.repository.BeginOperation(ctx, operation); err != nil {
			return Lease{}, err
		}
		if err := s.repository.CommitOperation(ctx, opID); err != nil {
			return Lease{}, fmt.Errorf("finalize review claim: %w", err)
		}
		return lease, nil
	}
	return Lease{}, fmt.Errorf("%w: task status is %q", ErrNotReady, status)
}

// Heartbeat extends an unexpired lease. By default it requires the exact
// digest recorded by the lease; WithAcceptRevision rebinds to the current
// revision instead, attesting the caller reviewed the file as it stands.
func (s *Service) Heartbeat(ctx context.Context, start, taskID, leaseID string, ttl time.Duration, opts ...RevisionOption) (Lease, error) {
	options := revisionOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	if ttl <= 0 {
		ttl = DefaultLeaseTTL
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return Lease{}, err
	}
	_, file, err := findTask(snapshot, taskID)
	if err != nil {
		return Lease{}, err
	}
	lease, ok, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return Lease{}, err
	}
	if !ok || lease.LeaseID != leaseID {
		return Lease{}, ErrLeaseRequired
	}
	if lease.TaskDigest != file.Digest {
		if !options.acceptRevision {
			return Lease{}, digestConflict(lease.TaskDigest, file.Digest)
		}
		if !snapshot.Report.Valid {
			return Lease{}, validationError(snapshot.Report.Diagnostics)
		}
		if lease.Stale(s.now()) {
			return Lease{}, ErrConflict
		}
		return s.rebindToCurrent(ctx, lease, file, ttl)
	}
	now := s.now()
	return s.repository.Heartbeat(ctx, leaseID, file.Digest, now, now.Add(ttl))
}

// AcceptRevision rebinds a current lease to a task revision after its owner
// has inspected an external edit and supplied that exact digest. It does not
// overwrite the source document.
func (s *Service) AcceptRevision(ctx context.Context, start, taskID, leaseID, expectedDigest string, ttl time.Duration) (Lease, error) {
	if ttl <= 0 {
		ttl = DefaultLeaseTTL
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return Lease{}, err
	}
	if !snapshot.Report.Valid {
		return Lease{}, validationError(snapshot.Report.Diagnostics)
	}
	_, file, err := findTask(snapshot, taskID)
	if err != nil {
		return Lease{}, err
	}
	if expectedDigest == "" || file.Digest != expectedDigest {
		return Lease{}, fmt.Errorf("%w: supplied digest %s does not match current %s", ErrConflict, shortDigest(expectedDigest), shortDigest(file.Digest))
	}
	lease, ok, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return Lease{}, err
	}
	if !ok || lease.LeaseID != leaseID {
		return Lease{}, ErrLeaseRequired
	}
	if lease.Stale(s.now()) {
		return Lease{}, ErrConflict
	}
	return s.rebindToCurrent(ctx, lease, file, ttl)
}

// rebindToCurrent journal-rebinds a live lease to the file's current
// digest and extends it. Callers have already validated the lease token
// and liveness.
func (s *Service) rebindToCurrent(ctx context.Context, lease Lease, file workspace.SourceFile, ttl time.Duration) (Lease, error) {
	now := s.now()
	lease.TaskDigest = file.Digest
	lease.Heartbeat = now
	lease.ExpiresAt = now.Add(ttl)
	opID, err := s.newID()
	if err != nil {
		return Lease{}, fmt.Errorf("generate lease revision operation ID: %w", err)
	}
	operation := Operation{
		ID: opID, TaskID: lease.TaskID, Path: file.Path, BaseDigest: file.Digest, NewDigest: file.Digest,
		ExpectedLeaseID: lease.LeaseID, AllowRevisionMismatch: true, NoFileWrite: true, LeaseAfter: &lease, CreatedAt: now,
	}
	if err := s.repository.BeginOperation(ctx, operation); err != nil {
		return Lease{}, err
	}
	if err := s.repository.CommitOperation(ctx, opID); err != nil {
		return Lease{}, fmt.Errorf("%w: accept task revision in coordinator: %v", ErrUnavailable, err)
	}
	return lease, nil
}

// Transfer moves a task lease to another local worktree/session after explicit
// operator acknowledgement. The lease token changes so the former owner loses
// authority immediately.
func (s *Service) Transfer(ctx context.Context, start, taskID, oldLeaseID, worktreeID, sessionID string, acknowledged bool, ttl time.Duration) (Lease, error) {
	if !acknowledged {
		return Lease{}, ErrAcknowledgementRequired
	}
	if worktreeID == "" || sessionID == "" {
		return Lease{}, fmt.Errorf("new worktree and session identities are required")
	}
	if ttl <= 0 {
		ttl = DefaultLeaseTTL
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return Lease{}, err
	}
	_, file, err := findTask(snapshot, taskID)
	if err != nil {
		return Lease{}, err
	}
	newLeaseID, err := s.newID()
	if err != nil {
		return Lease{}, fmt.Errorf("generate transferred lease ID: %w", err)
	}
	now := s.now()
	return s.repository.Transfer(ctx, oldLeaseID, newLeaseID, worktreeID, sessionID, file.Digest, now, ttl)
}

// Release returns a leased task to the unassigned queue and removes the lease.
// An awaiting_review task keeps that status while ownership is released.
func (s *Service) Release(ctx context.Context, start, taskID, leaseID string, opts ...RevisionOption) (string, error) {
	options := revisionOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return "", err
	}
	if !snapshot.Report.Valid {
		return "", validationError(snapshot.Report.Diagnostics)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return "", err
	}
	lease, ok, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return "", err
	}
	if !ok || lease.LeaseID != leaseID {
		return "", ErrLeaseRequired
	}
	if lease.Stale(s.now()) {
		return "", ErrConflict
	}
	mismatch := lease.TaskDigest != file.Digest
	if mismatch && !options.acceptRevision {
		return "", digestConflict(lease.TaskDigest, file.Digest)
	}
	status, _ := doc.Fields["status"].(string)
	if status == "awaiting_review" {
		if err := s.repository.ReleaseLease(ctx, leaseID); err != nil {
			return "", err
		}
		return file.Digest, nil
	}
	if status != "in_progress" && status != "blocked" {
		return "", fmt.Errorf("%w: cannot release a task in %q", ErrTransition, status)
	}
	now := s.now()
	raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
	if err != nil {
		return "", err
	}
	updated, err := updateTaskFields(doc.Path, raw, "unassigned", now)
	if err != nil {
		return "", err
	}
	newDigest := digestBytes(updated)
	opID, err := s.newID()
	if err != nil {
		return "", fmt.Errorf("generate guarded operation ID: %w", err)
	}
	operation := Operation{ID: opID, TaskID: taskID, Path: doc.Path, BaseDigest: digest, NewDigest: newDigest, ExpectedLeaseID: leaseID, AllowRevisionMismatch: mismatch && options.acceptRevision, DeleteLeaseAfter: true, CreatedAt: now}
	return newDigest, s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated)
}

// Transition performs a guarded lifecycle change while retaining the current
// lease except for terminal done/cancelled states.
func (s *Service) Transition(ctx context.Context, start, taskID, leaseID, target string, opts ...RevisionOption) (string, error) {
	options := revisionOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return "", err
	}
	if !snapshot.Report.Valid {
		return "", validationError(snapshot.Report.Diagnostics)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return "", err
	}
	lease, ok, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return "", err
	}
	if !ok || lease.LeaseID != leaseID {
		return "", ErrLeaseRequired
	}
	now := s.now()
	if lease.Stale(now) {
		return "", ErrConflict
	}
	mismatch := lease.TaskDigest != file.Digest
	if mismatch && !options.acceptRevision {
		return "", digestConflict(lease.TaskDigest, file.Digest)
	}
	from, _ := doc.Fields["status"].(string)
	if !allowedTransition(from, target) {
		return "", fmt.Errorf("%w: %s -> %s", ErrTransition, from, target)
	}
	if target == "done" {
		if !criteriaSatisfied(doc.Fields["acceptance_criteria"]) {
			return "", fmt.Errorf("%w: every acceptance criterion must be satisfied", ErrNotReady)
		}
		if !dependenciesDone(snapshot, doc) {
			return "", fmt.Errorf("%w: all dependencies must be done", ErrNotReady)
		}
	}
	raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
	if err != nil {
		return "", err
	}
	updated, err := updateTaskFields(doc.Path, raw, target, now)
	if err != nil {
		return "", err
	}
	newDigest := digestBytes(updated)
	opID, err := s.newID()
	if err != nil {
		return "", fmt.Errorf("generate guarded operation ID: %w", err)
	}
	operation := Operation{ID: opID, TaskID: taskID, Path: doc.Path, BaseDigest: digest, NewDigest: newDigest, ExpectedLeaseID: leaseID, AllowRevisionMismatch: mismatch && options.acceptRevision, CreatedAt: now}
	if target == "done" || target == "cancelled" {
		operation.DeleteLeaseAfter = true
	} else {
		lease.TaskDigest = newDigest
		lease.Heartbeat = now
		lease.ExpiresAt = now.Add(DefaultLeaseTTL)
		operation.LeaseAfter = &lease
	}
	if err := s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated); err != nil {
		return "", err
	}
	return newDigest, nil
}

// Reopen moves a terminal task back to the unassigned queue after the caller
// supplies the exact current digest. It is atomic with the journal and refuses
// to proceed while any lease remains for the task.
func (s *Service) Reopen(ctx context.Context, start, taskID, expectedDigest string) (string, error) {
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return "", err
	}
	if !snapshot.Report.Valid {
		return "", validationError(snapshot.Report.Diagnostics)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return "", err
	}
	if expectedDigest == "" || expectedDigest != file.Digest {
		return "", ErrConflict
	}
	status, _ := doc.Fields["status"].(string)
	if status != "done" && status != "cancelled" {
		return "", fmt.Errorf("%w: cannot reopen a task in %q", ErrTransition, status)
	}
	if _, exists, err := s.repository.Lease(ctx, taskID); err != nil {
		return "", err
	} else if exists {
		return "", ErrConflict
	}
	raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
	if err != nil {
		return "", err
	}
	if digest != expectedDigest {
		return "", ErrConflict
	}
	now := s.now()
	updated, err := updateTaskFields(doc.Path, raw, "unassigned", now)
	if err != nil {
		return "", err
	}
	newDigest := digestBytes(updated)
	opID, err := s.newID()
	if err != nil {
		return "", fmt.Errorf("generate guarded reopen operation ID: %w", err)
	}
	operation := Operation{ID: opID, TaskID: taskID, Path: doc.Path, BaseDigest: digest, NewDigest: newDigest, CreatedAt: now}
	return newDigest, s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated)
}

// Recover releases a stale lease only after explicit acknowledgement that its
// former owner has stopped. If the document still says in_progress, the
// journaled write returns it to unassigned using the current document digest.
func (s *Service) Recover(ctx context.Context, start, taskID string, acknowledged bool, opts ...RecoverOption) error {
	options := recoverOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	if !acknowledged {
		return ErrAcknowledgementRequired
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return err
	}
	lease, ok, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrLeaseRequired
	}
	now := s.now()
	selfReclaim := options.callerWorktree != "" && options.callerWorktree == lease.WorktreeID
	if !lease.Stale(now) && !selfReclaim {
		return fmt.Errorf("%w: lease has not expired; use transfer with explicit takeover", ErrConflict)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return err
	}
	status, _ := doc.Fields["status"].(string)
	if status != "in_progress" {
		return s.repository.ReleaseLease(ctx, lease.LeaseID)
	}
	if !snapshot.Report.Valid {
		return validationError(snapshot.Report.Diagnostics)
	}
	raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
	if err != nil {
		return err
	}
	if digest != file.Digest {
		return ErrConflict
	}
	updated, err := updateTaskFields(doc.Path, raw, "unassigned", now)
	if err != nil {
		return err
	}
	newDigest := digestBytes(updated)
	opID, err := s.newID()
	if err != nil {
		return fmt.Errorf("generate guarded operation ID: %w", err)
	}
	operation := Operation{ID: opID, TaskID: taskID, Path: doc.Path, BaseDigest: digest, NewDigest: newDigest, ExpectedLeaseID: lease.LeaseID, AllowRevisionMismatch: true, DeleteLeaseAfter: true, CreatedAt: now}
	return s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated)
}

// CriterionResult is the outcome of recording one verified acceptance
// criterion on a claimed task.
type CriterionResult struct {
	TaskID    string `json:"task_id"`
	Criterion string `json:"criterion"`
	Satisfied bool   `json:"satisfied"`
	Digest    string `json:"digest"`
}

// ScopeResult is the outcome of replacing a claimed task's path scopes.
type ScopeResult struct {
	TaskID     string   `json:"task_id"`
	PathScopes []string `json:"path_scopes"`
	Digest     string   `json:"digest"`
}

// Cancel moves any non-terminal task to cancelled, ending its lease when one
// exists. A leased task requires the current lease token; an unassigned task
// is guarded by the current file digest through the operation journal.
func (s *Service) Cancel(ctx context.Context, start, taskID, leaseID string, opts ...RevisionOption) (string, error) {
	options := revisionOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return "", err
	}
	if !snapshot.Report.Valid {
		return "", validationError(snapshot.Report.Diagnostics)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return "", err
	}
	status := fieldStringValue(doc.Fields["status"])
	if status == "done" || status == "cancelled" {
		return "", fmt.Errorf("%w: %s -> cancelled", ErrTransition, status)
	}
	now := s.now()
	lease, hasLease, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return "", err
	}
	mismatch := false
	if hasLease {
		if leaseID == "" || lease.LeaseID != leaseID {
			return "", ErrLeaseRequired
		}
		if lease.Stale(now) {
			return "", ErrConflict
		}
		mismatch = lease.TaskDigest != file.Digest
		if mismatch && !options.acceptRevision {
			return "", digestConflict(lease.TaskDigest, file.Digest)
		}
	} else if leaseID != "" {
		return "", ErrLeaseRequired
	}
	raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
	if err != nil {
		return "", err
	}
	updated, err := updateTaskFields(doc.Path, raw, "cancelled", now)
	if err != nil {
		return "", err
	}
	newDigest := digestBytes(updated)
	opID, err := s.newID()
	if err != nil {
		return "", fmt.Errorf("generate guarded operation ID: %w", err)
	}
	operation := Operation{
		ID: opID, TaskID: taskID, Path: doc.Path,
		BaseDigest: digest, NewDigest: newDigest,
		ExpectedLeaseID:       leaseID,
		AllowRevisionMismatch: hasLease && mismatch && options.acceptRevision,
		DeleteLeaseAfter:      hasLease,
		CreatedAt:             now,
	}
	if err := s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated); err != nil {
		return "", err
	}
	return newDigest, nil
}

// VerifyCriterion marks one acceptance criterion satisfied on a claimed task
// and advances updated_at. The criterion must be identified by its exact text
// and be unique in the task.
func (s *Service) VerifyCriterion(ctx context.Context, start, taskID, leaseID, criterion string, opts ...RevisionOption) (CriterionResult, error) {
	options := revisionOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	criterion = strings.TrimSpace(criterion)
	if criterion == "" {
		return CriterionResult{}, fmt.Errorf("criterion text is required")
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return CriterionResult{}, err
	}
	if !snapshot.Report.Valid {
		return CriterionResult{}, validationError(snapshot.Report.Diagnostics)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return CriterionResult{}, err
	}
	status := fieldStringValue(doc.Fields["status"])
	if status == "done" || status == "cancelled" {
		return CriterionResult{}, fmt.Errorf("%w: cannot verify a criterion on a %s task", ErrTransition, status)
	}
	lease, ok, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return CriterionResult{}, err
	}
	if !ok || lease.LeaseID != leaseID {
		return CriterionResult{}, ErrLeaseRequired
	}
	now := s.now()
	if lease.Stale(now) {
		return CriterionResult{}, ErrConflict
	}
	mismatch := lease.TaskDigest != file.Digest
	if mismatch && !options.acceptRevision {
		return CriterionResult{}, digestConflict(lease.TaskDigest, file.Digest)
	}
	index, already, err := criterionIndex(doc, criterion)
	if err != nil {
		return CriterionResult{}, err
	}
	raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
	if err != nil {
		return CriterionResult{}, err
	}
	updated := raw
	if !already {
		updated, err = document.SetCriterionSatisfied(doc.Path, raw, index, true)
		if err != nil {
			return CriterionResult{}, err
		}
	}
	updated, err = document.SetScalarField(doc.Path, updated, "updated_at", now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return CriterionResult{}, err
	}
	newDigest := digestBytes(updated)
	opID, err := s.newID()
	if err != nil {
		return CriterionResult{}, fmt.Errorf("generate guarded operation ID: %w", err)
	}
	lease.TaskDigest = newDigest
	lease.Heartbeat = now
	lease.ExpiresAt = now.Add(DefaultLeaseTTL)
	operation := Operation{
		ID: opID, TaskID: taskID, Path: doc.Path,
		BaseDigest: digest, NewDigest: newDigest,
		ExpectedLeaseID:       leaseID,
		AllowRevisionMismatch: mismatch && options.acceptRevision,
		LeaseAfter:            &lease,
		CreatedAt:             now,
	}
	if err := s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated); err != nil {
		return CriterionResult{}, err
	}
	return CriterionResult{TaskID: taskID, Criterion: criterion, Satisfied: true, Digest: newDigest}, nil
}

// UpdateScopes replaces a claimed task's path scopes and rebinds the lease to
// the resulting digest in one journaled operation. Use it when execution
// reveals a planned edit outside the scopes set at claim time; never hand-edit
// path_scopes on a claimed task.
func (s *Service) UpdateScopes(ctx context.Context, start, taskID, leaseID string, scopes []string, opts ...RevisionOption) (ScopeResult, error) {
	options := revisionOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	normalized, err := pathscope.Normalize(scopes)
	if err != nil {
		return ScopeResult{}, err
	}
	if len(normalized) == 0 {
		return ScopeResult{}, fmt.Errorf("at least one path scope is required")
	}
	snapshot, err := s.freshSnapshot(ctx, start)
	if err != nil {
		return ScopeResult{}, err
	}
	if !snapshot.Report.Valid {
		return ScopeResult{}, validationError(snapshot.Report.Diagnostics)
	}
	doc, file, err := findTask(snapshot, taskID)
	if err != nil {
		return ScopeResult{}, err
	}
	status := fieldStringValue(doc.Fields["status"])
	if status == "done" || status == "cancelled" {
		return ScopeResult{}, fmt.Errorf("%w: cannot change scopes on a %s task", ErrTransition, status)
	}
	lease, ok, err := s.repository.Lease(ctx, taskID)
	if err != nil {
		return ScopeResult{}, err
	}
	if !ok || lease.LeaseID != leaseID {
		return ScopeResult{}, ErrLeaseRequired
	}
	now := s.now()
	if lease.Stale(now) {
		return ScopeResult{}, ErrConflict
	}
	mismatch := lease.TaskDigest != file.Digest
	if mismatch && !options.acceptRevision {
		return ScopeResult{}, digestConflict(lease.TaskDigest, file.Digest)
	}
	raw, digest, err := workspace.ReadTaskFile(ctx, snapshot.Report.Root, doc.Path)
	if err != nil {
		return ScopeResult{}, err
	}
	updated, err := document.SetStringListField(doc.Path, raw, "path_scopes", normalized)
	if err != nil {
		return ScopeResult{}, err
	}
	updated, err = document.SetScalarField(doc.Path, updated, "updated_at", now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return ScopeResult{}, err
	}
	newDigest := digestBytes(updated)
	opID, err := s.newID()
	if err != nil {
		return ScopeResult{}, fmt.Errorf("generate guarded operation ID: %w", err)
	}
	lease.TaskDigest = newDigest
	lease.Heartbeat = now
	lease.ExpiresAt = now.Add(DefaultLeaseTTL)
	operation := Operation{
		ID: opID, TaskID: taskID, Path: doc.Path,
		BaseDigest: digest, NewDigest: newDigest,
		ExpectedLeaseID:       leaseID,
		AllowRevisionMismatch: mismatch && options.acceptRevision,
		LeaseAfter:            &lease,
		CreatedAt:             now,
	}
	if err := s.applyFileOperation(ctx, snapshot.Report.Root, operation, updated); err != nil {
		return ScopeResult{}, err
	}
	return ScopeResult{TaskID: taskID, PathScopes: normalized, Digest: newDigest}, nil
}

func criterionIndex(doc document.Document, criterion string) (int, bool, error) {
	items, ok := doc.Fields["acceptance_criteria"].([]any)
	if !ok {
		return 0, false, fmt.Errorf("%w: task has no acceptance criteria", ErrInvalidTask)
	}
	found := -1
	satisfied := false
	for index, item := range items {
		criterionMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		text, _ := criterionMap["text"].(string)
		if strings.TrimSpace(text) != criterion {
			continue
		}
		if found >= 0 {
			return 0, false, fmt.Errorf("acceptance criterion %q is ambiguous; make the texts unique before verifying", criterion)
		}
		found = index
		satisfied, _ = criterionMap["satisfied"].(bool)
	}
	if found < 0 {
		return 0, false, fmt.Errorf("task has no acceptance criterion %q", criterion)
	}
	return found, satisfied, nil
}

func fieldStringValue(value any) string {
	text, _ := value.(string)
	return text
}

func (s *Service) freshSnapshot(ctx context.Context, start string) (workspace.Snapshot, error) {
	snapshot, err := s.workspace.Read(ctx, start)
	if err != nil {
		return workspace.Snapshot{}, fmt.Errorf("read current workspace for coordination: %w", err)
	}
	if err := s.reconcile(ctx, snapshot); err != nil {
		return workspace.Snapshot{}, err
	}
	snapshot, err = s.workspace.Read(ctx, start)
	if err != nil {
		return workspace.Snapshot{}, fmt.Errorf("refresh workspace after journal recovery: %w", err)
	}
	return snapshot, nil
}

func (s *Service) reconcile(ctx context.Context, snapshot workspace.Snapshot) error {
	operations, err := s.repository.PendingOperations(ctx)
	if err != nil {
		return fmt.Errorf("%w: inspect guarded operation journal: %v", ErrUnavailable, err)
	}
	for _, operation := range operations {
		if operation.NoFileWrite {
			if err := s.repository.CommitOperation(ctx, operation.ID); err != nil {
				return fmt.Errorf("%w: finalize operation %s: %v", ErrUnavailable, operation.ID, err)
			}
			continue
		}
		_, digest, readErr := workspace.ReadTaskFile(ctx, snapshot.Report.Root, operation.Path)
		if readErr != nil {
			return fmt.Errorf("%w: reconcile operation %s: %v", ErrUnavailable, operation.ID, readErr)
		}
		switch digest {
		case operation.BaseDigest:
			if err := s.repository.AbortOperation(ctx, operation.ID); err != nil {
				return fmt.Errorf("%w: discard unapplied operation %s: %v", ErrUnavailable, operation.ID, err)
			}
		case operation.NewDigest:
			if err := s.repository.CommitOperation(ctx, operation.ID); err != nil {
				return fmt.Errorf("%w: finalize applied operation %s: %v", ErrUnavailable, operation.ID, err)
			}
		default:
			return fmt.Errorf("%w: operation %s expected %s or %s but found %s; inspect the task and recover explicitly", ErrUnavailable, operation.ID, operation.BaseDigest, operation.NewDigest, digest)
		}
	}
	return nil
}

func (s *Service) applyFileOperation(ctx context.Context, root string, operation Operation, updated []byte) error {
	if err := s.repository.BeginOperation(ctx, operation); err != nil {
		return err
	}
	digest, err := workspace.WriteTaskFile(ctx, root, operation.Path, operation.BaseDigest, updated)
	if err != nil {
		if errors.Is(err, workspace.ErrDocumentConflict) {
			return fmt.Errorf("%w: task document changed before atomic replacement", ErrConflict)
		}
		return fmt.Errorf("%w: guarded task write did not finish; journal recovery is required: %v", ErrUnavailable, err)
	}
	if digest != operation.NewDigest {
		return fmt.Errorf("%w: guarded write digest did not match its journal", ErrUnavailable)
	}
	if err := s.repository.CommitOperation(ctx, operation.ID); err != nil {
		return fmt.Errorf("%w: task document changed but coordinator journal could not be finalized: %v", ErrUnavailable, err)
	}
	return nil
}

func findTask(snapshot workspace.Snapshot, taskID string) (document.Document, workspace.SourceFile, error) {
	var doc document.Document
	for _, candidate := range snapshot.Documents {
		if candidate.ID == taskID && candidate.Kind == document.KindTask {
			doc = candidate
			break
		}
	}
	if doc.ID == "" {
		for _, sealed := range snapshot.Sealed {
			if sealed.ID == taskID {
				return document.Document{}, workspace.SourceFile{}, fmt.Errorf("%w: task %s is sealed in %s; run `dyad task unarchive %s` before claiming or transitioning it", ErrInvalidTask, taskID, sealed.PackPath, taskID)
			}
		}
		return document.Document{}, workspace.SourceFile{}, fmt.Errorf("%w: task %s is not a valid current task document", ErrInvalidTask, taskID)
	}
	for _, file := range snapshot.Files {
		if file.Path == doc.Path && file.Valid {
			for _, diagnostic := range snapshot.Report.Diagnostics {
				if diagnostic.Path == doc.Path && diagnostic.Severity == document.SeverityError {
					return document.Document{}, workspace.SourceFile{}, fmt.Errorf("%w: task %s has diagnostic %s", ErrInvalidTask, taskID, diagnostic.Code)
				}
			}
			return doc, file, nil
		}
	}
	return document.Document{}, workspace.SourceFile{}, fmt.Errorf("%w: task %s has no current source file", ErrInvalidTask, taskID)
}

func taskReadiness(tasks []TaskReadiness, id string) *TaskReadiness {
	for index := range tasks {
		if tasks[index].ID == id {
			return &tasks[index]
		}
	}
	return nil
}

func dependenciesDone(snapshot workspace.Snapshot, doc document.Document) bool {
	byID := make(map[string]document.Document, len(snapshot.Documents))
	for _, candidate := range snapshot.Documents {
		byID[candidate.ID] = candidate
	}
	for _, dependencyID := range stringList(doc.Fields["depends_on"]) {
		dependency, exists := byID[dependencyID]
		if !exists || dependency.Kind != document.KindTask || dependency.Fields["status"] != "done" {
			return false
		}
	}
	return true
}

func criteriaSatisfied(value any) bool {
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		return false
	}
	for _, item := range items {
		criterion, ok := item.(map[string]any)
		if !ok || criterion["satisfied"] != true {
			return false
		}
	}
	return true
}

func allowedTransition(from, to string) bool {
	switch from {
	case "in_progress":
		return to == "blocked" || to == "awaiting_review" || to == "done" || to == "cancelled"
	case "blocked":
		return to == "in_progress" || to == "cancelled"
	case "awaiting_review":
		return to == "in_progress" || to == "blocked" || to == "done" || to == "cancelled"
	default:
		return false
	}
}

func updateTaskFields(path string, raw []byte, status string, now time.Time) ([]byte, error) {
	updated, err := document.SetScalarField(path, raw, "status", status)
	if err != nil {
		return nil, fmt.Errorf("update task status: %w", err)
	}
	updated, err = document.SetScalarField(path, updated, "updated_at", now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, fmt.Errorf("update task timestamp: %w", err)
	}
	return updated, nil
}

func digestBytes(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func validationError(diagnostics []document.Diagnostic) error {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == document.SeverityError {
			return fmt.Errorf("%w: %s: %s", ErrInvalidTask, diagnostic.Code, diagnostic.Message)
		}
	}
	return ErrInvalidTask
}

// IsCoordinationError reports whether an error requires an operator-facing
// coordination response rather than a generic filesystem error.
func IsCoordinationError(err error) bool {
	for _, target := range []error{ErrConflict, ErrUnavailable, ErrBootstrapNeeded, ErrLeaseRequired, ErrInvalidTask, ErrNotReady, ErrTransition} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

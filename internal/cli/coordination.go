package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/coordination"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

var errCoordinationReported = errors.New("coordination operation failed")

type coordinationHandle struct {
	service  *coordination.Service
	store    *coordsqlite.Store
	identity coordination.LocalIdentity
	root     string
}

type coordinationStatus struct {
	Identity coordination.LocalIdentity `json:"identity"`
	Leases   []coordination.Lease       `json:"leases"`
}

type operationResult struct {
	TaskID string `json:"task_id"`
	Status string `json:"status,omitempty"`
	Digest string `json:"digest,omitempty"`
	Done   bool   `json:"done"`
}

func newReadyCommand(git workspace.Git, out io.Writer) *cobra.Command {
	var start string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ready [PATH]",
		Short: "List tasks ready to claim from current workspace files",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				start = args[0]
			}
			handle, err := openCoordination(cmd.Context(), git, start)
			if err != nil {
				return reportCoordinationError(out, asJSON, err)
			}
			defer handle.store.Close()
			result, err := handle.service.Readiness(cmd.Context(), start)
			if err != nil {
				return reportCoordinationError(out, asJSON, err)
			}
			if asJSON {
				if err := writeJSON(out, result); err != nil {
					return err
				}
			} else {
				if err := writeReadiness(out, result); err != nil {
					return err
				}
				if questions, qerr := workspace.NewService(git).ListQuestions(cmd.Context(), start, "open"); qerr == nil && len(questions) > 0 {
					critical := 0
					for _, question := range questions {
						if question.Priority == "critical" {
							critical++
						}
					}
					if _, err := fmt.Fprintf(out, "\nOpen questions: %d (%d critical). Run `dyad question list` for full text.\n", len(questions), critical); err != nil {
						return err
					}
				}
			}
			if !result.Valid {
				return errValidation
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&start, "path", ".", "repository path to inspect")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	return cmd
}

func newCoordinationCommand(git workspace.Git, out, errOut io.Writer) *cobra.Command {
	root := &cobra.Command{Use: "coord", Short: "Bootstrap and inspect local task coordination", Args: cobra.NoArgs}
	init := &cobra.Command{
		Use:   "init [PATH]",
		Short: "Initialize local coordinator state or join an existing linked-worktree coordinator",
		Args:  cobra.MaximumNArgs(1),
	}
	var initPath string
	var initJSON, initAcknowledge bool
	init.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			initPath = args[0]
		}
		rootPath, err := gitRoot(cmd.Context(), git, initPath)
		if err != nil {
			return reportCoordinationError(out, initJSON, err)
		}
		stateRoot, err := coordination.StateRoot()
		if err != nil {
			return reportCoordinationError(out, initJSON, err)
		}
		confirm := func() bool {
			return confirmOperator(cmd, initAcknowledge, errOut, "Confirm that no prior Dyad worker remains in this local repository. Create a new coordination domain?")
		}
		gitDirs, ok := git.(coordination.GitDirectories)
		if !ok {
			return reportCoordinationError(out, initJSON, fmt.Errorf("Git adapter does not expose local coordinator identity paths"))
		}
		store, identity, err := coordsqlite.BootstrapLocal(cmd.Context(), gitDirs, rootPath, stateRoot, confirm)
		if err != nil {
			return reportCoordinationError(out, initJSON, err)
		}
		defer store.Close()
		if initJSON {
			return writeJSON(out, identity)
		}
		_, err = fmt.Fprintf(out, "Local coordination ready: coordinator %s, worktree %s\n", identity.CoordinatorID, identity.WorktreeID)
		return err
	}
	init.Flags().StringVar(&initPath, "path", ".", "repository path to initialize")
	init.Flags().BoolVar(&initAcknowledge, "confirm-no-prior-workers", false, "confirm no prior worker remains when stdin is non-interactive")
	init.Flags().BoolVar(&initJSON, "json", false, "write a machine-readable result")

	recover := &cobra.Command{
		Use:   "recover [PATH]",
		Short: "Recover missing or corrupt local coordinator state after checking active work",
		Args:  cobra.MaximumNArgs(1),
	}
	var recoverPath string
	var recoverJSON, recoverAcknowledge bool
	recover.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			recoverPath = args[0]
		}
		rootPath, err := gitRoot(cmd.Context(), git, recoverPath)
		if err != nil {
			return reportCoordinationError(out, recoverJSON, err)
		}
		stateRoot, err := coordination.StateRoot()
		if err != nil {
			return reportCoordinationError(out, recoverJSON, err)
		}
		confirm := func() bool {
			return confirmOperator(cmd, recoverAcknowledge, errOut, "Confirm that no prior Dyad worker remains. Recovery may require clearing unverified local claims. Continue?")
		}
		gitDirs, ok := git.(coordination.GitDirectories)
		if !ok {
			return reportCoordinationError(out, recoverJSON, fmt.Errorf("Git adapter does not expose local coordinator identity paths"))
		}
		store, identity, err := coordsqlite.RecoverLocal(cmd.Context(), gitDirs, rootPath, stateRoot, confirm)
		if err != nil {
			return reportCoordinationError(out, recoverJSON, err)
		}
		defer store.Close()
		if recoverJSON {
			return writeJSON(out, identity)
		}
		_, err = fmt.Fprintf(out, "Local coordination recovered: coordinator %s, worktree %s\n", identity.CoordinatorID, identity.WorktreeID)
		return err
	}
	recover.Flags().StringVar(&recoverPath, "path", ".", "repository path to recover")
	recover.Flags().BoolVar(&recoverAcknowledge, "confirm-no-prior-workers", false, "confirm no prior worker remains when stdin is non-interactive")
	recover.Flags().BoolVar(&recoverJSON, "json", false, "write a machine-readable result")

	status := &cobra.Command{
		Use:   "status [PATH]",
		Short: "Show local coordinator identity and leases",
		Args:  cobra.MaximumNArgs(1),
	}
	var statusPath string
	var statusJSON bool
	status.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			statusPath = args[0]
		}
		handle, err := openCoordination(cmd.Context(), git, statusPath)
		if err != nil {
			return reportCoordinationError(out, statusJSON, err)
		}
		defer handle.store.Close()
		leases, err := handle.store.Leases(cmd.Context())
		if err != nil {
			return reportCoordinationError(out, statusJSON, err)
		}
		result := coordinationStatus{Identity: handle.identity, Leases: make([]coordination.Lease, 0, len(leases))}
		for _, lease := range leases {
			result.Leases = append(result.Leases, lease)
		}
		sort.Slice(result.Leases, func(i, j int) bool { return result.Leases[i].TaskID < result.Leases[j].TaskID })
		if statusJSON {
			return writeJSON(out, result)
		}
		if _, err := fmt.Fprintf(out, "Coordinator %s\nWorktree %s\n", result.Identity.CoordinatorID, result.Identity.WorktreeID); err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, lease := range result.Leases {
			state := "active"
			if lease.Stale(now) {
				state = "stale/unverified"
			}
			if _, err := fmt.Fprintf(out, "%s %s on %s (%s; expires %s)\n", lease.TaskID, state, lease.WorktreeID, lease.LeaseID, lease.ExpiresAt.Format(time.RFC3339)); err != nil {
				return err
			}
		}
		return nil
	}
	status.Flags().StringVar(&statusPath, "path", ".", "repository path to inspect")
	status.Flags().BoolVar(&statusJSON, "json", false, "write a machine-readable result")
	root.AddCommand(init, recover, status)
	return root
}

// resolveTaskRefArg resolves a TASK_ID argument that may be a canonical
// UUIDv7 or a workspace-relative .dyad/tasks/<slug>.md path (optionally
// @-prefixed) to the canonical UUID, using the workspace service. The UUID
// remains the identity every downstream service operates on.
func resolveTaskRefArg(ctx context.Context, service *workspace.Service, start, ref string) (string, error) {
	return service.ResolveTaskRef(ctx, start, ref)
}

func newTaskCoordinationCommand(git workspace.Git, service *workspace.Service, out, errOut io.Writer) *cobra.Command {
	root := &cobra.Command{Use: "task", Short: "Claim and transition workspace tasks", Args: cobra.NoArgs}

	claim := &cobra.Command{Use: "claim TASK_ID", Short: "Claim a ready task and mark it in progress", Args: cobra.ExactArgs(1)}
	var claimPath, claimSession string
	var claimTTL time.Duration
	var claimJSON bool
	claim.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, claimPath)
		if err != nil {
			return reportCoordinationError(out, claimJSON, err)
		}
		defer handle.store.Close()
		if claimSession == "" {
			claimSession, err = defaultSessionID(cmd.Context(), git, claimPath)
			if err != nil {
				return err
			}
		}
		taskID, err := resolveTaskRefArg(cmd.Context(), service, claimPath, args[0])
		if err != nil {
			return reportCoordinationError(out, claimJSON, err)
		}
		lease, err := handle.service.Claim(cmd.Context(), claimPath, taskID, handle.identity.WorktreeID, claimSession, claimTTL)
		if err != nil {
			return reportCoordinationError(out, claimJSON, err)
		}
		return writeLease(out, claimJSON, "Claimed", lease)
	}
	claim.Flags().StringVar(&claimPath, "path", ".", "repository path containing the task")
	claim.Flags().StringVar(&claimSession, "session", "", "local agent session ID (generated when omitted)")
	claim.Flags().DurationVar(&claimTTL, "ttl", coordination.DefaultLeaseTTL, "lease renewal window")
	claim.Flags().BoolVar(&claimJSON, "json", false, "write a machine-readable result")

	heartbeat := &cobra.Command{Use: "heartbeat TASK_ID", Short: "Renew a task lease before its deadline", Args: cobra.ExactArgs(1)}
	var heartbeatPath, heartbeatLease string
	var heartbeatTTL time.Duration
	var heartbeatAccept bool
	var heartbeatJSON bool
	heartbeat.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, heartbeatPath)
		if err != nil {
			return reportCoordinationError(out, heartbeatJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, heartbeatPath, args[0])
		if err != nil {
			return reportCoordinationError(out, heartbeatJSON, err)
		}
		heartbeatLease, err = resolveLeaseToken(cmd.Context(), handle, taskID, heartbeatLease)
		if err != nil {
			return reportCoordinationError(out, heartbeatJSON, err)
		}
		lease, err := handle.service.Heartbeat(cmd.Context(), heartbeatPath, taskID, heartbeatLease, heartbeatTTL, revisionOpts(heartbeatAccept)...)
		if err != nil {
			return reportCoordinationError(out, heartbeatJSON, err)
		}
		return writeLease(out, heartbeatJSON, "Renewed", lease)
	}
	heartbeat.Flags().StringVar(&heartbeatPath, "path", ".", "repository path containing the task")
	heartbeat.Flags().StringVar(&heartbeatLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	heartbeat.Flags().BoolVar(&heartbeatAccept, "accept-revision", false, "rebind to the current task revision instead of failing on digest mismatch")
	heartbeat.Flags().DurationVar(&heartbeatTTL, "ttl", coordination.DefaultLeaseTTL, "lease renewal window")
	heartbeat.Flags().BoolVar(&heartbeatJSON, "json", false, "write a machine-readable result")

	acceptRevision := &cobra.Command{Use: "accept-revision TASK_ID", Short: "Rebind your lease after reviewing an external task edit", Args: cobra.ExactArgs(1)}
	var revisionPath, revisionLease, revisionDigest string
	var revisionTTL time.Duration
	var revisionJSON bool
	acceptRevision.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, revisionPath)
		if err != nil {
			return reportCoordinationError(out, revisionJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, revisionPath, args[0])
		if err != nil {
			return reportCoordinationError(out, revisionJSON, err)
		}
		revisionLease, err = resolveLeaseToken(cmd.Context(), handle, taskID, revisionLease)
		if err != nil {
			return reportCoordinationError(out, revisionJSON, err)
		}
		lease, err := handle.service.AcceptRevision(cmd.Context(), revisionPath, taskID, revisionLease, revisionDigest, revisionTTL)
		if err != nil {
			return reportCoordinationError(out, revisionJSON, err)
		}
		return writeLease(out, revisionJSON, "Accepted revision", lease)
	}
	acceptRevision.Flags().StringVar(&revisionPath, "path", ".", "repository path containing the task")
	acceptRevision.Flags().StringVar(&revisionLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	_ = acceptRevision.MarkFlagRequired("digest")
	acceptRevision.Flags().StringVar(&revisionDigest, "digest", "", "SHA-256 of the exact task revision you reviewed")
	_ = acceptRevision.MarkFlagRequired("digest")
	acceptRevision.Flags().DurationVar(&revisionTTL, "ttl", coordination.DefaultLeaseTTL, "lease renewal window")
	acceptRevision.Flags().BoolVar(&revisionJSON, "json", false, "write a machine-readable result")

	release := &cobra.Command{Use: "release TASK_ID", Short: "Release a task lease and return active work to unassigned", Args: cobra.ExactArgs(1)}
	var releasePath, releaseLease string
	var releaseAccept bool
	var releaseJSON bool
	release.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, releasePath)
		if err != nil {
			return reportCoordinationError(out, releaseJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, releasePath, args[0])
		if err != nil {
			return reportCoordinationError(out, releaseJSON, err)
		}
		releaseLease, err = resolveLeaseToken(cmd.Context(), handle, taskID, releaseLease)
		if err != nil {
			return reportCoordinationError(out, releaseJSON, err)
		}
		digest, err := handle.service.Release(cmd.Context(), releasePath, taskID, releaseLease, revisionOpts(releaseAccept)...)
		if err != nil {
			return reportCoordinationError(out, releaseJSON, err)
		}
		return writeOperation(out, releaseJSON, operationResult{TaskID: taskID, Status: "unassigned or awaiting_review", Digest: digest, Done: true}, "Released")
	}
	release.Flags().StringVar(&releasePath, "path", ".", "repository path containing the task")
	release.Flags().StringVar(&releaseLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	release.Flags().BoolVar(&releaseAccept, "accept-revision", false, "rebind to the current task revision instead of failing on digest mismatch")
	release.Flags().BoolVar(&releaseJSON, "json", false, "write a machine-readable result")

	transition := &cobra.Command{Use: "transition TASK_ID STATUS", Short: "Apply a guarded lifecycle transition", Args: cobra.ExactArgs(2)}
	var transitionPath, transitionLease string
	var transitionAccept bool
	var transitionJSON bool
	transition.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, transitionPath)
		if err != nil {
			return reportCoordinationError(out, transitionJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, transitionPath, args[0])
		if err != nil {
			return reportCoordinationError(out, transitionJSON, err)
		}
		transitionLease, err = resolveLeaseToken(cmd.Context(), handle, taskID, transitionLease)
		if err != nil {
			return reportCoordinationError(out, transitionJSON, err)
		}
		digest, err := handle.service.Transition(cmd.Context(), transitionPath, taskID, transitionLease, args[1], revisionOpts(transitionAccept)...)
		if err != nil {
			return reportCoordinationError(out, transitionJSON, err)
		}
		return writeOperation(out, transitionJSON, operationResult{TaskID: taskID, Status: args[1], Digest: digest, Done: true}, "Updated")
	}
	transition.Flags().StringVar(&transitionPath, "path", ".", "repository path containing the task")
	transition.Flags().StringVar(&transitionLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	transition.Flags().BoolVar(&transitionAccept, "accept-revision", false, "rebind to the current task revision instead of failing on digest mismatch")
	transition.Flags().BoolVar(&transitionJSON, "json", false, "write a machine-readable result")

	complete := &cobra.Command{Use: "complete TASK_ID", Short: "Complete a task after guarded validation", Args: cobra.ExactArgs(1)}
	var completePath, completeLease string
	var completeAccept bool
	var completeJSON bool
	complete.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, completePath)
		if err != nil {
			return reportCoordinationError(out, completeJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, completePath, args[0])
		if err != nil {
			return reportCoordinationError(out, completeJSON, err)
		}
		completeLease, err = resolveLeaseToken(cmd.Context(), handle, taskID, completeLease)
		if err != nil {
			return reportCoordinationError(out, completeJSON, err)
		}
		digest, err := handle.service.Transition(cmd.Context(), completePath, taskID, completeLease, "done", revisionOpts(completeAccept)...)
		if err != nil {
			return reportCoordinationError(out, completeJSON, err)
		}
		return writeOperation(out, completeJSON, operationResult{TaskID: taskID, Status: "done", Digest: digest, Done: true}, "Completed")
	}
	complete.Flags().StringVar(&completePath, "path", ".", "repository path containing the task")
	complete.Flags().StringVar(&completeLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	complete.Flags().BoolVar(&completeAccept, "accept-revision", false, "rebind to the current task revision instead of failing on digest mismatch")
	complete.Flags().BoolVar(&completeJSON, "json", false, "write a machine-readable result")

	reopen := &cobra.Command{Use: "reopen TASK_ID", Short: "Reopen a terminal task using its exact current digest", Args: cobra.ExactArgs(1)}
	var reopenPath, reopenDigest string
	var reopenJSON bool
	reopen.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, reopenPath)
		if err != nil {
			return reportCoordinationError(out, reopenJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, reopenPath, args[0])
		if err != nil {
			return reportCoordinationError(out, reopenJSON, err)
		}
		digest, err := handle.service.Reopen(cmd.Context(), reopenPath, taskID, reopenDigest)
		if err != nil {
			return reportCoordinationError(out, reopenJSON, err)
		}
		return writeOperation(out, reopenJSON, operationResult{TaskID: taskID, Status: "unassigned", Digest: digest, Done: true}, "Reopened")
	}
	reopen.Flags().StringVar(&reopenPath, "path", ".", "repository path containing the task")
	reopen.Flags().StringVar(&reopenDigest, "digest", "", "SHA-256 of the exact terminal task revision you reviewed")
	_ = reopen.MarkFlagRequired("digest")
	reopen.Flags().BoolVar(&reopenJSON, "json", false, "write a machine-readable result")

	transfer := &cobra.Command{Use: "transfer TASK_ID", Short: "Transfer a lease to this worktree after explicit takeover", Args: cobra.ExactArgs(1)}
	var transferPath, transferLease, transferSession string
	var transferTTL time.Duration
	var transferJSON, transferAcknowledge bool
	transfer.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, transferPath)
		if err != nil {
			return reportCoordinationError(out, transferJSON, err)
		}
		defer handle.store.Close()
		if transferSession == "" {
			transferSession, err = defaultSessionID(cmd.Context(), git, transferPath)
			if err != nil {
				return err
			}
		}
		acknowledged := confirmOperator(cmd, transferAcknowledge, errOut, "Confirm that the current task owner has stopped. Transfer will revoke its lease token. Continue?")
		taskID, err := resolveTaskRefArg(cmd.Context(), service, transferPath, args[0])
		if err != nil {
			return reportCoordinationError(out, transferJSON, err)
		}
		lease, err := handle.service.Transfer(cmd.Context(), transferPath, taskID, transferLease, handle.identity.WorktreeID, transferSession, acknowledged, transferTTL)
		if err != nil {
			return reportCoordinationError(out, transferJSON, err)
		}
		return writeLease(out, transferJSON, "Transferred", lease)
	}
	transfer.Flags().StringVar(&transferPath, "path", ".", "repository path containing the task")
	transfer.Flags().StringVar(&transferLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	_ = transfer.MarkFlagRequired("lease")
	transfer.Flags().StringVar(&transferSession, "session", "", "new local agent session ID (generated when omitted)")
	transfer.Flags().DurationVar(&transferTTL, "ttl", coordination.DefaultLeaseTTL, "lease renewal window")
	transfer.Flags().BoolVar(&transferAcknowledge, "confirm-owner-stopped", false, "confirm takeover when stdin is non-interactive")
	transfer.Flags().BoolVar(&transferJSON, "json", false, "write a machine-readable result")

	recover := &cobra.Command{Use: "recover TASK_ID", Short: "Recover an expired unverified lease after checking worker liveness", Args: cobra.ExactArgs(1)}
	var recoverPath string
	var recoverJSON, recoverAcknowledge bool
	recover.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, recoverPath)
		if err != nil {
			return reportCoordinationError(out, recoverJSON, err)
		}
		defer handle.store.Close()
		acknowledged := confirmOperator(cmd, recoverAcknowledge, errOut, "Confirm that the previous task owner has stopped. Recover this stale lease?")
		taskID, err := resolveTaskRefArg(cmd.Context(), service, recoverPath, args[0])
		if err != nil {
			return reportCoordinationError(out, recoverJSON, err)
		}
		if err := handle.service.Recover(cmd.Context(), recoverPath, taskID, acknowledged, coordination.WithCallerWorktree(handle.identity.WorktreeID)); err != nil {
			return reportCoordinationError(out, recoverJSON, err)
		}
		return writeOperation(out, recoverJSON, operationResult{TaskID: taskID, Done: true}, "Recovered")
	}
	recover.Flags().StringVar(&recoverPath, "path", ".", "repository path containing the task")
	recover.Flags().BoolVar(&recoverAcknowledge, "confirm-owner-stopped", false, "confirm recovery when stdin is non-interactive")
	recover.Flags().BoolVar(&recoverJSON, "json", false, "write a machine-readable result")

	cancel := &cobra.Command{Use: "cancel TASK_ID", Short: "Cancel a non-terminal task and end any lease", Args: cobra.ExactArgs(1)}
	var cancelPath, cancelLease string
	var cancelAccept, cancelJSON bool
	cancel.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, cancelPath)
		if err != nil {
			return reportCoordinationError(out, cancelJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, cancelPath, args[0])
		if err != nil {
			return reportCoordinationError(out, cancelJSON, err)
		}
		cancelLease, err = resolveOptionalLeaseToken(cmd.Context(), handle, taskID, cancelLease)
		if err != nil {
			return reportCoordinationError(out, cancelJSON, err)
		}
		digest, err := handle.service.Cancel(cmd.Context(), cancelPath, taskID, cancelLease, revisionOpts(cancelAccept)...)
		if err != nil {
			return reportCoordinationError(out, cancelJSON, err)
		}
		return writeOperation(out, cancelJSON, operationResult{TaskID: taskID, Status: "cancelled", Digest: digest, Done: true}, "Cancelled")
	}
	cancel.Flags().StringVar(&cancelPath, "path", ".", "repository path containing the task")
	cancel.Flags().StringVar(&cancelLease, "lease", "", "lease token (optional for unassigned tasks; defaults to this worktree's stored lease)")
	cancel.Flags().BoolVar(&cancelAccept, "accept-revision", false, "rebind to the current task revision instead of failing on digest mismatch")
	cancel.Flags().BoolVar(&cancelJSON, "json", false, "write a machine-readable result")

	verifyCriterion := &cobra.Command{Use: "verify-criterion TASK_ID", Short: "Mark one acceptance criterion satisfied with a tool-owned timestamp", Args: cobra.ExactArgs(1)}
	var criterionPath, criterionLease, criterionText string
	var criterionAccept, criterionJSON bool
	verifyCriterion.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, criterionPath)
		if err != nil {
			return reportCoordinationError(out, criterionJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, criterionPath, args[0])
		if err != nil {
			return reportCoordinationError(out, criterionJSON, err)
		}
		criterionLease, err = resolveLeaseToken(cmd.Context(), handle, taskID, criterionLease)
		if err != nil {
			return reportCoordinationError(out, criterionJSON, err)
		}
		result, err := handle.service.VerifyCriterion(cmd.Context(), criterionPath, taskID, criterionLease, criterionText, revisionOpts(criterionAccept)...)
		if err != nil {
			return reportCoordinationError(out, criterionJSON, err)
		}
		if criterionJSON {
			return writeJSON(out, result)
		}
		_, err = fmt.Fprintf(out, "Verified criterion on %s: %s\nDigest: %s\n", result.TaskID, result.Criterion, result.Digest)
		return err
	}
	verifyCriterion.Flags().StringVar(&criterionPath, "path", ".", "repository path containing the task")
	verifyCriterion.Flags().StringVar(&criterionLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	verifyCriterion.Flags().StringVar(&criterionText, "criterion", "", "exact acceptance criterion text to mark satisfied (required)")
	_ = verifyCriterion.MarkFlagRequired("criterion")
	verifyCriterion.Flags().BoolVar(&criterionAccept, "accept-revision", false, "rebind to the current task revision instead of failing on digest mismatch")
	verifyCriterion.Flags().BoolVar(&criterionJSON, "json", false, "write a machine-readable result")

	setScopes := &cobra.Command{Use: "set-scopes TASK_ID", Short: "Replace a claimed task's path scopes with tool-owned metadata", Args: cobra.ExactArgs(1)}
	var scopePath, scopeLease string
	var scopeValues []string
	var scopeAccept, scopeJSON bool
	setScopes.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, scopePath)
		if err != nil {
			return reportCoordinationError(out, scopeJSON, err)
		}
		defer handle.store.Close()
		taskID, err := resolveTaskRefArg(cmd.Context(), service, scopePath, args[0])
		if err != nil {
			return reportCoordinationError(out, scopeJSON, err)
		}
		scopeLease, err = resolveLeaseToken(cmd.Context(), handle, taskID, scopeLease)
		if err != nil {
			return reportCoordinationError(out, scopeJSON, err)
		}
		result, err := handle.service.UpdateScopes(cmd.Context(), scopePath, taskID, scopeLease, scopeValues, revisionOpts(scopeAccept)...)
		if err != nil {
			return reportCoordinationError(out, scopeJSON, err)
		}
		if scopeJSON {
			return writeJSON(out, result)
		}
		_, err = fmt.Fprintf(out, "Updated scopes on %s: %s\nDigest: %s\n", result.TaskID, strings.Join(result.PathScopes, ", "), result.Digest)
		return err
	}
	setScopes.Flags().StringVar(&scopePath, "path", ".", "repository path containing the task")
	setScopes.Flags().StringVar(&scopeLease, "lease", "", "lease token (optional; defaults to this worktree's stored lease)")
	setScopes.Flags().StringArrayVar(&scopeValues, "scope", nil, "workspace-relative path scope (full replacement; may be repeated)")
	_ = setScopes.MarkFlagRequired("scope")
	setScopes.Flags().BoolVar(&scopeAccept, "accept-revision", false, "rebind to the current task revision instead of failing on digest mismatch")
	setScopes.Flags().BoolVar(&scopeJSON, "json", false, "write a machine-readable result")

	root.AddCommand(claim, heartbeat, acceptRevision, release, transition, complete, reopen, cancel, verifyCriterion, setScopes, transfer, recover)
	root.AddCommand(newTaskArchiveCommand(service, out, errOut), newTaskUnarchiveCommand(service, out, errOut))
	return root
}

// resolveOptionalLeaseToken returns the explicit token, the stored lease for
// this worktree, or empty when the task has no lease. A foreign lease still
// requires an explicit token.
func resolveOptionalLeaseToken(ctx context.Context, handle *coordinationHandle, taskID, provided string) (string, error) {
	if provided != "" {
		return provided, nil
	}
	lease, ok, err := handle.store.Lease(ctx, taskID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	if lease.WorktreeID != handle.identity.WorktreeID {
		return "", fmt.Errorf("%w: stored lease belongs to another worktree; pass --lease explicitly to cancel", coordination.ErrLeaseRequired)
	}
	return lease.LeaseID, nil
}

// resolveLeaseToken returns the explicitly supplied token, or resolves
// the stored lease for taskID when it belongs to the caller's worktree.
// This lets same-worktree agent invocations operate without plumbing the
// claim token through every process; foreign leases still require the
// explicit token.
func resolveLeaseToken(ctx context.Context, handle *coordinationHandle, taskID, provided string) (string, error) {
	if provided != "" {
		return provided, nil
	}
	lease, ok, err := handle.store.Lease(ctx, taskID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", coordination.ErrLeaseRequired
	}
	if lease.WorktreeID != handle.identity.WorktreeID {
		return "", fmt.Errorf("%w: stored lease belongs to another worktree; pass --lease explicitly", coordination.ErrLeaseRequired)
	}
	return lease.LeaseID, nil
}

// defaultSessionID prefers the persisted per-worktree session identity so
// separate agent invocations share one identity.
func defaultSessionID(ctx context.Context, git workspace.Git, start string) (string, error) {
	if id, err := app.WorktreeSessionID(ctx, git, start); err == nil {
		return id, nil
	}
	return newSessionID()
}

func revisionOpts(accept bool) []coordination.RevisionOption {
	if accept {
		return []coordination.RevisionOption{coordination.WithAcceptRevision()}
	}
	return nil
}

func openCoordination(ctx context.Context, git workspace.Git, start string) (*coordinationHandle, error) {
	handle, err := app.OpenCoordination(ctx, git, start)
	if err != nil {
		return nil, err
	}
	return &coordinationHandle{service: handle.Service, store: handle.Store, identity: handle.Identity, root: handle.Root}, nil
}

func gitRoot(ctx context.Context, git workspace.Git, start string) (string, error) {
	return app.GitRoot(ctx, git, start)
}

func confirmOperator(cmd *cobra.Command, acknowledged bool, errOut io.Writer, prompt string) bool {
	if acknowledged {
		return true
	}
	input, ok := cmd.InOrStdin().(*os.File)
	if !ok {
		return false
	}
	info, err := input.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if _, err := fmt.Fprintf(errOut, "%s [y/N] ", prompt); err != nil {
		return false
	}
	answer, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	answer = strings.TrimSpace(answer)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
}

func reportCoordinationError(out io.Writer, asJSON bool, err error) error {
	if !asJSON {
		failure := coordination.DescribeFailure(err)
		return fmt.Errorf("%s: %w", failure.Remediation, err)
	}
	if writeErr := writeJSON(out, coordination.DescribeFailure(err)); writeErr != nil {
		return writeErr
	}
	return errCoordinationReported
}

func writeReadiness(out io.Writer, result coordination.Readiness) error {
	status := "valid"
	if !result.Valid {
		status = "invalid"
	}
	if _, err := fmt.Fprintf(out, "Workspace %s: %s; %d ready task(s)\n", result.WorkspaceID, status, countReady(result.Tasks)); err != nil {
		return err
	}
	for _, task := range result.Tasks {
		if !task.Ready {
			continue
		}
		if _, err := fmt.Fprintf(out, "%s %s\n  %s\n", task.ID, task.Title, task.Path); err != nil {
			return err
		}
	}
	for _, diagnostic := range result.Diagnostics {
		if err := writeDiagnostic(out, diagnostic); err != nil {
			return err
		}
	}
	return nil
}

func countReady(tasks []coordination.TaskReadiness) int {
	count := 0
	for _, task := range tasks {
		if task.Ready {
			count++
		}
	}
	return count
}

func writeLease(out io.Writer, asJSON bool, verb string, lease coordination.Lease) error {
	if asJSON {
		return writeJSON(out, lease)
	}
	_, err := fmt.Fprintf(out, "%s %s; lease %s; renew before %s\n", verb, lease.TaskID, lease.LeaseID, lease.ExpiresAt.Format(time.RFC3339))
	return err
}

func writeOperation(out io.Writer, asJSON bool, result operationResult, verb string) error {
	if asJSON {
		return writeJSON(out, result)
	}
	_, err := fmt.Fprintf(out, "%s %s (%s)\n", verb, result.TaskID, result.Status)
	return err
}

func newSessionID() (string, error) {
	return app.NewSessionID()
}

var _ context.Context

// --- Question commands (raise, list, show, resolve, check-release) ---

// errQuestionReported marks failures whose full message was already written
// to output (duplicate, not found, blocked release), mapping to exit code 1.
var errQuestionReported = errors.New("question operation reported")

func newQuestionCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:   "question",
		Short: "Raise, list, show, and resolve open questions in .dyad/questions",
		Long: "Open questions are filed quietly while working and described in full when reported: " +
			"never report only that questions were recorded, a count, or IDs. Resolve in-session when the human answers.",
		Args: cobra.NoArgs,
	}

	var raisePath, raiseQuestion, raiseContext, raisePriority, raiseTask, raiseRelease string
	var raiseScopes []string
	var raiseJSON bool
	raise := &cobra.Command{
		Use:   "raise",
		Short: "File a new open question in .dyad/questions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := service.RaiseQuestion(cmd.Context(), raisePath, workspace.QuestionInput{
				Question: raiseQuestion, Context: raiseContext, Priority: raisePriority,
				TaskID: raiseTask, ReleaseID: raiseRelease, PathScopes: raiseScopes,
			})
			if err != nil {
				return reportQuestionError(out, raiseJSON, err)
			}
			if raiseJSON {
				return writeJSON(out, result)
			}
			if _, err := fmt.Fprintf(out, "Raised open question %s (%s) at %s\nQuestion: %s\n", result.Question.ID, result.Question.Priority, result.Question.Path, result.Question.Question); err != nil {
				return err
			}
			if err := writeQuestionDetail(out, result.Question); err != nil {
				return err
			}
			for _, similar := range result.Similar {
				if _, err := fmt.Fprintf(out, "Similar open question %s (%s): %s (%s)\n", similar.ID, similar.Priority, similar.Question, similar.Path); err != nil {
					return err
				}
			}
			return nil
		},
	}
	raise.Flags().StringVar(&raisePath, "path", ".", "repository path containing the workspace")
	raise.Flags().StringVar(&raiseQuestion, "question", "", "question text (required)")
	raise.Flags().StringVar(&raiseContext, "context", "", "why this blocks or matters (required)")
	raise.Flags().StringVar(&raisePriority, "priority", "", "critical, high, medium, or low (default medium)")
	raise.Flags().StringVar(&raiseTask, "task", "", "anchoring task UUIDv7")
	raise.Flags().StringVar(&raiseRelease, "release", "", "anchoring release UUIDv7")
	raise.Flags().StringArrayVar(&raiseScopes, "scope", nil, "workspace-relative path scope; may be repeated")
	raise.Flags().BoolVar(&raiseJSON, "json", false, "write a machine-readable result")
	root.AddCommand(raise)

	var listPath, listStatus, listTask, listRelease string
	var listJSON bool
	list := &cobra.Command{
		Use:   "list",
		Short: "List open questions with their full text",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			records, err := service.ListQuestions(cmd.Context(), listPath, listStatus)
			if err != nil {
				return reportQuestionError(out, listJSON, err)
			}
			filtered := make([]workspace.QuestionRecord, 0, len(records))
			for _, record := range records {
				if listTask != "" && record.TaskID != listTask {
					continue
				}
				if listRelease != "" && record.ReleaseID != listRelease {
					continue
				}
				filtered = append(filtered, record)
			}
			if listJSON {
				return writeJSON(out, filtered)
			}
			if _, err := fmt.Fprintf(out, "Questions: %d\n", len(filtered)); err != nil {
				return err
			}
			for index, record := range filtered {
				if _, err := fmt.Fprintf(out, "\n%d. [%s/%s] %s %s\n", index+1, record.Priority, record.Status, record.ID, record.Question); err != nil {
					return err
				}
				if err := writeQuestionDetail(out, record); err != nil {
					return err
				}
			}
			return nil
		},
	}
	list.Flags().StringVar(&listPath, "path", ".", "repository path containing the workspace")
	list.Flags().StringVar(&listStatus, "status", "", "open or resolved; omit for all")
	list.Flags().StringVar(&listTask, "task", "", "only questions anchored to this task UUIDv7")
	list.Flags().StringVar(&listRelease, "release", "", "only questions anchored to this release UUIDv7")
	list.Flags().BoolVar(&listJSON, "json", false, "write a machine-readable result")
	root.AddCommand(list)

	var showPath string
	var showJSON bool
	show := &cobra.Command{
		Use:   "show QUESTION_ID",
		Short: "Show one open question in full",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			record, err := service.GetQuestion(cmd.Context(), showPath, args[0])
			if err != nil {
				return reportQuestionError(out, showJSON, err)
			}
			if showJSON {
				return writeJSON(out, record)
			}
			if _, err := fmt.Fprintf(out, "[%s/%s] %s %s\n", record.Priority, record.Status, record.ID, record.Question); err != nil {
				return err
			}
			return writeQuestionDetail(out, record)
		},
	}
	show.Flags().StringVar(&showPath, "path", ".", "repository path containing the workspace")
	show.Flags().BoolVar(&showJSON, "json", false, "write a machine-readable result")
	root.AddCommand(show)

	var resolvePath, resolveDecision, resolveConsequences string
	var resolveAccepted, resolveJSON bool
	resolve := &cobra.Command{
		Use:   "resolve QUESTION_ID",
		Short: "Record a decision resolving an open question",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := service.ResolveQuestion(cmd.Context(), resolvePath, args[0], workspace.ResolveQuestionInput{
				Decision: resolveDecision, Consequences: resolveConsequences, Accepted: resolveAccepted,
			})
			if err != nil {
				if errors.Is(err, workspace.ErrDuplicateQuestion) || errors.Is(err, workspace.ErrQuestionNotFound) ||
					errors.Is(err, workspace.ErrQuestionResolved) || errors.Is(err, workspace.ErrDocumentConflict) || errors.Is(err, workspace.ErrManagedPath) {
					return reportQuestionError(out, resolveJSON, err)
				}
				if _, writeErr := fmt.Fprintf(out, "error: %v\n", err); writeErr != nil {
					return writeErr
				}
				return errQuestionReported
			}
			if resolveJSON {
				return writeJSON(out, result)
			}
			if _, err := fmt.Fprintf(out, "Resolved question %s: %s\n", result.Question.ID, result.Question.Question); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(out, "Recorded decision %s (%s) at %s\n", result.Decision.ID, result.Decision.Status, result.Decision.Path); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(out, "Decision: %s\n", resolveDecision); err != nil {
				return err
			}
			if !resolveAccepted {
				if _, err := fmt.Fprintln(out, "Decision is proposed; it takes effect only when a human accepts it."); err != nil {
					return err
				}
			}
			return nil
		},
	}
	resolve.Flags().StringVar(&resolvePath, "path", ".", "repository path containing the workspace")
	resolve.Flags().StringVar(&resolveDecision, "decision", "", "chosen decision text (required)")
	resolve.Flags().StringVar(&resolveConsequences, "consequences", "", "expected consequences")
	resolve.Flags().BoolVar(&resolveAccepted, "accepted", false, "record that a human explicitly agreed to this decision")
	resolve.Flags().BoolVar(&resolveJSON, "json", false, "write a machine-readable result")
	root.AddCommand(resolve)

	var checkPath string
	var checkForce, checkJSON bool
	checkRelease := &cobra.Command{
		Use:   "check-release RELEASE_ID",
		Short: "Report open critical questions blocking a release; --force records an override",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := service.CheckRelease(cmd.Context(), checkPath, args[0], checkForce)
			blocked := err != nil && errors.Is(err, workspace.ErrReleaseBlocked)
			if err != nil && !blocked {
				if errors.Is(err, workspace.ErrDocumentConflict) || errors.Is(err, workspace.ErrManagedPath) {
					return reportQuestionError(out, checkJSON, err)
				}
				if _, writeErr := fmt.Fprintf(out, "error: %v\n", err); writeErr != nil {
					return writeErr
				}
				return errQuestionReported
			}
			if checkJSON {
				if writeErr := writeJSON(out, result); writeErr != nil {
					return writeErr
				}
				if blocked {
					return errQuestionReported
				}
				return nil
			}
			if len(result.Blockers) == 0 {
				_, writeErr := fmt.Fprintf(out, "No open critical questions block release %s.\n", args[0])
				return writeErr
			}
			header := fmt.Sprintf("Release %s is blocked by %d open critical question(s):\n", args[0], len(result.Blockers))
			if result.Overridden {
				header = fmt.Sprintf("Release %s proceeds with a recorded override (forced=true) despite %d open critical question(s):\n", args[0], len(result.Blockers))
			}
			if _, err := fmt.Fprint(out, header); err != nil {
				return err
			}
			for index, blocker := range result.Blockers {
				if _, err := fmt.Fprintf(out, "\n%d. [%s] %s %s\n", index+1, blocker.Priority, blocker.ID, blocker.Question); err != nil {
					return err
				}
				if err := writeQuestionDetail(out, blocker); err != nil {
					return err
				}
			}
			if blocked {
				if _, err := fmt.Fprintln(out, "\nfix: resolve the question(s) above or rerun with --force to record an override on the release."); err != nil {
					return err
				}
				return errQuestionReported
			}
			return nil
		},
	}
	checkRelease.Flags().StringVar(&checkPath, "path", ".", "repository path containing the workspace")
	checkRelease.Flags().BoolVar(&checkForce, "force", false, "record forced=true on the release document to override blockers")
	checkRelease.Flags().BoolVar(&checkJSON, "json", false, "write a machine-readable result")
	root.AddCommand(checkRelease)
	return root
}

func writeQuestionDetail(out io.Writer, record workspace.QuestionRecord) error {
	anchors := make([]string, 0, 3)
	if record.TaskID != "" {
		anchors = append(anchors, "task "+record.TaskID)
	}
	if record.ReleaseID != "" {
		anchors = append(anchors, "release "+record.ReleaseID)
	}
	if len(record.PathScopes) > 0 {
		anchors = append(anchors, "scopes "+strings.Join(record.PathScopes, ", "))
	}
	if len(anchors) == 0 {
		anchors = append(anchors, "none recorded")
	}
	if _, err := fmt.Fprintf(out, "  path: %s\n  anchor: %s\n", record.Path, strings.Join(anchors, "; ")); err != nil {
		return err
	}
	if record.Context != "" {
		if _, err := fmt.Fprintf(out, "  context: %s\n", record.Context); err != nil {
			return err
		}
	}
	if record.ResolutionDecisionID != "" {
		if _, err := fmt.Fprintf(out, "  resolution: decision %s resolved at %s\n", record.ResolutionDecisionID, record.ResolvedAt); err != nil {
			return err
		}
	}
	return nil
}

func reportQuestionError(out io.Writer, asJSON bool, err error) error {
	var duplicate *workspace.DuplicateQuestionError
	if errors.As(err, &duplicate) {
		if asJSON {
			payload := map[string]any{"error": err.Error(), "existing": duplicate.Existing}
			if writeErr := writeJSON(out, payload); writeErr != nil {
				return writeErr
			}
		} else if _, writeErr := fmt.Fprintf(out, "error: duplicate open question: %s (%s) already asks: %s\n  fix: resolve or reference the existing question instead of filing a second one.\n", duplicate.Existing.ID, duplicate.Existing.Path, duplicate.Existing.Question); writeErr != nil {
			return writeErr
		}
		return errQuestionReported
	}
	if asJSON {
		if writeErr := writeJSON(out, map[string]any{"error": err.Error()}); writeErr != nil {
			return writeErr
		}
	} else if _, writeErr := fmt.Fprintf(out, "error: %v\n", err); writeErr != nil {
		return writeErr
	}
	if errors.Is(err, workspace.ErrQuestionNotFound) || errors.Is(err, workspace.ErrQuestionResolved) ||
		errors.Is(err, workspace.ErrDocumentConflict) || errors.Is(err, workspace.ErrManagedPath) {
		return errQuestionReported
	}
	return err
}

package previewcli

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

	"github.com/albetnov/dyad/internal/coordination"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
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
			} else if err := writeReadiness(out, result); err != nil {
				return err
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

func newTaskCoordinationCommand(git workspace.Git, out, errOut io.Writer) *cobra.Command {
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
			claimSession, err = newSessionID()
			if err != nil {
				return err
			}
		}
		lease, err := handle.service.Claim(cmd.Context(), claimPath, args[0], handle.identity.WorktreeID, claimSession, claimTTL)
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
	var heartbeatJSON bool
	heartbeat.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, heartbeatPath)
		if err != nil {
			return reportCoordinationError(out, heartbeatJSON, err)
		}
		defer handle.store.Close()
		lease, err := handle.service.Heartbeat(cmd.Context(), heartbeatPath, args[0], heartbeatLease, heartbeatTTL)
		if err != nil {
			return reportCoordinationError(out, heartbeatJSON, err)
		}
		return writeLease(out, heartbeatJSON, "Renewed", lease)
	}
	heartbeat.Flags().StringVar(&heartbeatPath, "path", ".", "repository path containing the task")
	heartbeat.Flags().StringVar(&heartbeatLease, "lease", "", "lease token returned by claim")
	_ = heartbeat.MarkFlagRequired("lease")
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
		lease, err := handle.service.AcceptRevision(cmd.Context(), revisionPath, args[0], revisionLease, revisionDigest, revisionTTL)
		if err != nil {
			return reportCoordinationError(out, revisionJSON, err)
		}
		return writeLease(out, revisionJSON, "Accepted revision", lease)
	}
	acceptRevision.Flags().StringVar(&revisionPath, "path", ".", "repository path containing the task")
	acceptRevision.Flags().StringVar(&revisionLease, "lease", "", "current lease token")
	_ = acceptRevision.MarkFlagRequired("lease")
	acceptRevision.Flags().StringVar(&revisionDigest, "digest", "", "SHA-256 of the exact task revision you reviewed")
	_ = acceptRevision.MarkFlagRequired("digest")
	acceptRevision.Flags().DurationVar(&revisionTTL, "ttl", coordination.DefaultLeaseTTL, "lease renewal window")
	acceptRevision.Flags().BoolVar(&revisionJSON, "json", false, "write a machine-readable result")

	release := &cobra.Command{Use: "release TASK_ID", Short: "Release a task lease and return active work to unassigned", Args: cobra.ExactArgs(1)}
	var releasePath, releaseLease string
	var releaseJSON bool
	release.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, releasePath)
		if err != nil {
			return reportCoordinationError(out, releaseJSON, err)
		}
		defer handle.store.Close()
		digest, err := handle.service.Release(cmd.Context(), releasePath, args[0], releaseLease)
		if err != nil {
			return reportCoordinationError(out, releaseJSON, err)
		}
		return writeOperation(out, releaseJSON, operationResult{TaskID: args[0], Status: "unassigned or awaiting_review", Digest: digest, Done: true}, "Released")
	}
	release.Flags().StringVar(&releasePath, "path", ".", "repository path containing the task")
	release.Flags().StringVar(&releaseLease, "lease", "", "lease token returned by claim")
	_ = release.MarkFlagRequired("lease")
	release.Flags().BoolVar(&releaseJSON, "json", false, "write a machine-readable result")

	transition := &cobra.Command{Use: "transition TASK_ID STATUS", Short: "Apply a guarded lifecycle transition", Args: cobra.ExactArgs(2)}
	var transitionPath, transitionLease string
	var transitionJSON bool
	transition.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, transitionPath)
		if err != nil {
			return reportCoordinationError(out, transitionJSON, err)
		}
		defer handle.store.Close()
		digest, err := handle.service.Transition(cmd.Context(), transitionPath, args[0], transitionLease, args[1])
		if err != nil {
			return reportCoordinationError(out, transitionJSON, err)
		}
		return writeOperation(out, transitionJSON, operationResult{TaskID: args[0], Status: args[1], Digest: digest, Done: true}, "Updated")
	}
	transition.Flags().StringVar(&transitionPath, "path", ".", "repository path containing the task")
	transition.Flags().StringVar(&transitionLease, "lease", "", "lease token returned by claim")
	_ = transition.MarkFlagRequired("lease")
	transition.Flags().BoolVar(&transitionJSON, "json", false, "write a machine-readable result")

	complete := &cobra.Command{Use: "complete TASK_ID", Short: "Complete a task after guarded validation", Args: cobra.ExactArgs(1)}
	var completePath, completeLease string
	var completeJSON bool
	complete.RunE = func(cmd *cobra.Command, args []string) error {
		handle, err := openCoordination(cmd.Context(), git, completePath)
		if err != nil {
			return reportCoordinationError(out, completeJSON, err)
		}
		defer handle.store.Close()
		digest, err := handle.service.Transition(cmd.Context(), completePath, args[0], completeLease, "done")
		if err != nil {
			return reportCoordinationError(out, completeJSON, err)
		}
		return writeOperation(out, completeJSON, operationResult{TaskID: args[0], Status: "done", Digest: digest, Done: true}, "Completed")
	}
	complete.Flags().StringVar(&completePath, "path", ".", "repository path containing the task")
	complete.Flags().StringVar(&completeLease, "lease", "", "lease token returned by claim")
	_ = complete.MarkFlagRequired("lease")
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
		digest, err := handle.service.Reopen(cmd.Context(), reopenPath, args[0], reopenDigest)
		if err != nil {
			return reportCoordinationError(out, reopenJSON, err)
		}
		return writeOperation(out, reopenJSON, operationResult{TaskID: args[0], Status: "unassigned", Digest: digest, Done: true}, "Reopened")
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
			transferSession, err = newSessionID()
			if err != nil {
				return err
			}
		}
		acknowledged := confirmOperator(cmd, transferAcknowledge, errOut, "Confirm that the current task owner has stopped. Transfer will revoke its lease token. Continue?")
		lease, err := handle.service.Transfer(cmd.Context(), transferPath, args[0], transferLease, handle.identity.WorktreeID, transferSession, acknowledged, transferTTL)
		if err != nil {
			return reportCoordinationError(out, transferJSON, err)
		}
		return writeLease(out, transferJSON, "Transferred", lease)
	}
	transfer.Flags().StringVar(&transferPath, "path", ".", "repository path containing the task")
	transfer.Flags().StringVar(&transferLease, "lease", "", "current lease token")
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
		if err := handle.service.Recover(cmd.Context(), recoverPath, args[0], acknowledged); err != nil {
			return reportCoordinationError(out, recoverJSON, err)
		}
		return writeOperation(out, recoverJSON, operationResult{TaskID: args[0], Done: true}, "Recovered")
	}
	recover.Flags().StringVar(&recoverPath, "path", ".", "repository path containing the task")
	recover.Flags().BoolVar(&recoverAcknowledge, "confirm-owner-stopped", false, "confirm recovery when stdin is non-interactive")
	recover.Flags().BoolVar(&recoverJSON, "json", false, "write a machine-readable result")

	root.AddCommand(claim, heartbeat, acceptRevision, release, transition, complete, reopen, transfer, recover)
	return root
}

func openCoordination(ctx context.Context, git workspace.Git, start string) (*coordinationHandle, error) {
	gitDirs, ok := git.(coordination.GitDirectories)
	if !ok {
		return nil, fmt.Errorf("Git adapter does not expose local coordinator identity paths")
	}
	root, err := gitRoot(ctx, git, start)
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
	return &coordinationHandle{service: coordination.NewService(workspace.NewService(git), store), store: store, identity: identity, root: root}, nil
}

func gitRoot(ctx context.Context, git workspace.Git, start string) (string, error) {
	if start == "" {
		start = "."
	}
	root, err := git.TopLevel(ctx, start)
	if err != nil {
		return "", fmt.Errorf("discover Git repository: %w", err)
	}
	return root, nil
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
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("generate local session ID: %w", err)
	}
	return id.String(), nil
}

var _ context.Context

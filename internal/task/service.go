package task

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/release"
)

// DecisionLookup resolves architectural decisions used as partial delivery
// rationale.
type DecisionLookup interface {
	Get(ctx context.Context, id core.DecisionID) (decision.Decision, error)
}

// ReleaseLookup resolves release milestones assigned to tasks.
type ReleaseLookup interface {
	Get(ctx context.Context, id core.ReleaseID) (release.Release, error)
}

// Service implements task use cases.
type Service struct {
	repo      Repository
	decisions DecisionLookup
	releases  ReleaseLookup
	clock     core.Clock
	onChange  core.ChangeHook
}

// NewService constructs a task service.
func NewService(repo Repository, decisions DecisionLookup, releases ReleaseLookup, clock core.Clock) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, decisions: decisions, releases: releases, clock: clock}
}

// SetChangeHook installs a callback invoked after successful ledger writes.
func (s *Service) SetChangeHook(hook core.ChangeHook) { s.onChange = hook }

// AddInput describes a new task.
type AddInput struct {
	ProjectID          core.ProjectID
	ParentID           *core.TaskID
	Title              string
	Description        string
	PathScopes         []string
	AcceptanceCriteria []AcceptanceCriterion
	ReleaseID          *core.ReleaseID
}

// ListInput filters tasks in a project. A nil facet is unconstrained. Status
// and Statuses are mutually exclusive; Statuses matches any listed status.
type ListInput struct {
	ProjectID core.ProjectID
	Status    *Status
	Statuses  []Status
	ReleaseID *core.ReleaseID
	// UnassignedRelease keeps only tasks without a release milestone. It is
	// mutually exclusive with ReleaseID.
	UnassignedRelease bool
	Owner             *OwnerFilter
	// Claimant is the claim label OwnerMine compares against.
	Claimant string
	Criteria *CriteriaFilter
}

// ClaimInput records self-reported ownership metadata.
type ClaimInput struct {
	TaskID core.TaskID
	Agent  AgentInfo
}

// UpdateStatusInput describes a task status change.
type UpdateStatusInput struct {
	TaskID  core.TaskID
	Status  Status
	Summary string

	// CompletionRatio marks partial delivery. Without a reason decision, the
	// update summary describes the remaining work.
	// Nil keeps the current tracking unless the target status is terminal.
	CompletionRatio *float64
	// PartialReasonDecisionID links the accepted ADR that justifies deferred
	// scope.
	PartialReasonDecisionID *core.DecisionID
}

// ReopenInput describes reopening completed work for another verification cycle.
type ReopenInput struct {
	TaskID                core.TaskID
	Reason                string
	NewAcceptanceCriteria []AcceptanceCriterion
}

// UpdateInfoInput describes editable task metadata. Nil fields are unchanged.
type UpdateInfoInput struct {
	TaskID             core.TaskID
	Title              *string
	Description        *string
	PathScopes         *[]string
	AcceptanceCriteria *[]AcceptanceCriterion
	DecisionIDs        *[]core.DecisionID
	ParentID           *core.TaskID
	ClearParent        bool
	ReleaseID          *core.ReleaseID
	ClearRelease       bool
}

// Add creates an unassigned task.
func (s *Service) Add(ctx context.Context, input AddInput) (Task, error) {
	if !input.ProjectID.Valid() {
		return Task{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return Task{}, fmt.Errorf("%w: title is required", core.ErrInvalidInput)
	}

	pathScopes, err := normalizePathScopes(input.PathScopes)
	if err != nil {
		return Task{}, err
	}
	acceptanceCriteria, err := normalizeAcceptanceCriteria(input.AcceptanceCriteria)
	if err != nil {
		return Task{}, err
	}

	if err := s.validateParent(ctx, input.ProjectID, 0, input.ParentID); err != nil {
		return Task{}, err
	}
	if err := s.validateRelease(ctx, input.ProjectID, input.ReleaseID); err != nil {
		return Task{}, err
	}

	now := s.clock.Now()
	created, err := s.repo.Create(ctx, Task{
		ProjectID:          input.ProjectID,
		ParentID:           input.ParentID,
		Title:              title,
		Description:        strings.TrimSpace(input.Description),
		PathScopes:         pathScopes,
		AcceptanceCriteria: acceptanceCriteria,
		ReleaseID:          cloneReleaseID(input.ReleaseID),
		Status:             StatusUnassigned,
		CreatedAt:          now,
		UpdatedAt:          now,
	})
	if err != nil {
		return Task{}, fmt.Errorf("create task: %w", err)
	}
	s.onChange.Notify(ctx, created.ProjectID)
	return created, nil
}

// List returns tasks for a project, optionally filtered by lifecycle status or
// statuses, release milestone or the absence of one, claim owner, and
// acceptance-criteria state.
func (s *Service) List(ctx context.Context, input ListInput) ([]Task, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.Status != nil && len(input.Statuses) > 0 {
		return nil, fmt.Errorf("%w: status and statuses are mutually exclusive", core.ErrInvalidInput)
	}
	if input.Status != nil && !input.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid status %q", core.ErrInvalidInput, *input.Status)
	}
	statusSet := make(map[Status]struct{}, len(input.Statuses))
	for _, status := range input.Statuses {
		if !status.Valid() {
			return nil, fmt.Errorf("%w: invalid status %q", core.ErrInvalidInput, status)
		}
		statusSet[status] = struct{}{}
	}
	if input.ReleaseID != nil && !input.ReleaseID.Valid() {
		return nil, fmt.Errorf("%w: release id is invalid", core.ErrInvalidInput)
	}
	if input.ReleaseID != nil && input.UnassignedRelease {
		return nil, fmt.Errorf("%w: release id conflicts with unreleased filter", core.ErrInvalidInput)
	}
	if input.Owner != nil && !input.Owner.Valid() {
		return nil, fmt.Errorf("%w: invalid owner filter %q", core.ErrInvalidInput, *input.Owner)
	}
	if input.Criteria != nil && !input.Criteria.Valid() {
		return nil, fmt.Errorf("%w: invalid criteria filter %q", core.ErrInvalidInput, *input.Criteria)
	}

	repositoryStatus := input.Status
	if len(input.Statuses) == 1 {
		repositoryStatus = &input.Statuses[0]
	}
	tasks, err := s.repo.List(ctx, input.ProjectID, repositoryStatus)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	if len(statusSet) > 0 {
		filtered := make([]Task, 0, len(tasks))
		for _, candidate := range tasks {
			if _, ok := statusSet[candidate.Status]; ok {
				filtered = append(filtered, candidate)
			}
		}
		tasks = filtered
	}
	if input.ReleaseID == nil && !input.UnassignedRelease && input.Owner == nil && input.Criteria == nil {
		return tasks, nil
	}

	now := s.clock.Now()
	filtered := make([]Task, 0, len(tasks))
	for _, candidate := range tasks {
		if input.ReleaseID != nil && (candidate.ReleaseID == nil || *candidate.ReleaseID != *input.ReleaseID) {
			continue
		}
		if input.UnassignedRelease && candidate.ReleaseID != nil {
			continue
		}
		if input.Owner != nil && !input.Owner.Matches(candidate, input.Claimant, now) {
			continue
		}
		if input.Criteria != nil && !input.Criteria.Matches(candidate) {
			continue
		}
		filtered = append(filtered, candidate)
	}
	return filtered, nil
}

// Get returns a single task.
func (s *Service) Get(ctx context.Context, id core.TaskID) (Task, error) {
	if !id.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}

	found, err := s.repo.Get(ctx, id)
	if err != nil {
		return Task{}, fmt.Errorf("get task: %w", err)
	}
	return found, nil
}

// HasChildren reports whether a task currently has child tasks.
func (s *Service) HasChildren(ctx context.Context, id core.TaskID) (bool, error) {
	if !id.Valid() {
		return false, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}
	hasChildren, err := s.repo.HasChildren(ctx, id)
	if err != nil {
		return false, fmt.Errorf("check task children: %w", err)
	}
	return hasChildren, nil
}

// GetByNumber resolves a project-local task number.
func (s *Service) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.TaskNumber) (Task, error) {
	if !projectID.Valid() {
		return Task{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if !number.Valid() {
		return Task{}, fmt.Errorf("%w: task number is required", core.ErrInvalidInput)
	}
	found, err := s.repo.GetByNumber(ctx, projectID, number)
	if err != nil {
		return Task{}, fmt.Errorf("get task %s: %w", number, err)
	}
	return found, nil
}

// Claim records advisory ownership metadata, requiring explicit takeover for another claimant.
func (s *Service) Claim(ctx context.Context, input ClaimInput) (Task, error) {
	if !input.TaskID.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}

	current, err := s.repo.Get(ctx, input.TaskID)
	if err != nil {
		return Task{}, fmt.Errorf("load task: %w", err)
	}
	if current.Status == StatusDone || current.Status == StatusCancelled {
		return Task{}, fmt.Errorf("%w: task %s is %s", core.ErrConflict, current.Number, current.Status)
	}

	claimed, err := s.repo.Claim(ctx, input.TaskID, normalizeAgent(input.Agent), s.clock.Now())
	if err != nil {
		return Task{}, fmt.Errorf("claim task: %w", err)
	}
	s.onChange.Notify(ctx, claimed.ProjectID)
	return claimed, nil
}

// Unclaim forcibly clears self-reported ownership metadata and returns a
// non-terminal task to unassigned. It is idempotent for an unclaimed,
// unassigned task and rejects finished work.
func (s *Service) Unclaim(ctx context.Context, id core.TaskID) (Task, error) {
	if !id.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}

	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return Task{}, fmt.Errorf("load task: %w", err)
	}
	if IsTerminal(current.Status) {
		return Task{}, fmt.Errorf("%w: task %s is %s", core.ErrConflict, current.Number, current.Status)
	}
	if current.Status == StatusUnassigned && !current.HasClaim() {
		return current, nil
	}

	cleared, err := s.repo.Unclaim(ctx, id, s.clock.Now())
	if err != nil {
		return Task{}, fmt.Errorf("unclaim task: %w", err)
	}
	s.onChange.Notify(ctx, cleared.ProjectID)
	return cleared, nil
}

// UpdateStatus applies a validated status transition. Claim metadata never
// authorizes or blocks an update.
func (s *Service) UpdateStatus(ctx context.Context, input UpdateStatusInput) (Task, error) {
	if !input.TaskID.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}
	if !input.Status.Valid() {
		return Task{}, fmt.Errorf("%w: invalid status %q", core.ErrInvalidInput, input.Status)
	}

	current, err := s.repo.Get(ctx, input.TaskID)
	if err != nil {
		return Task{}, fmt.Errorf("load task: %w", err)
	}
	if !CanTransition(current.Status, input.Status) {
		return Task{}, &TransitionError{Current: current.Status, Target: input.Status}
	}

	completionRatio, partialReason, err := s.resolvePartial(ctx, current, input)
	if err != nil {
		return Task{}, err
	}

	updated, err := s.repo.UpdateStatus(
		ctx,
		input.TaskID,
		current.Status,
		StatusUpdate{
			Status:                  input.Status,
			Summary:                 strings.TrimSpace(input.Summary),
			CompletionRatio:         completionRatio,
			PartialReasonDecisionID: partialReason,
		},
		s.clock.Now(),
	)
	if err != nil {
		return Task{}, fmt.Errorf("update task status: %w", err)
	}
	s.onChange.Notify(ctx, updated.ProjectID)
	return updated, nil
}

// Reopen returns a done task to the active queue and resets its criteria so
// they must be verified again. New criteria are appended as unverified.
func (s *Service) Reopen(ctx context.Context, input ReopenInput) (Task, error) {
	if !input.TaskID.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return Task{}, fmt.Errorf("%w: reopen reason is required", core.ErrInvalidInput)
	}
	current, err := s.repo.Get(ctx, input.TaskID)
	if err != nil {
		return Task{}, fmt.Errorf("load task: %w", err)
	}
	if current.Status != StatusDone {
		return Task{}, fmt.Errorf("%w: only done tasks can be reopened", core.ErrConflict)
	}
	if len(input.NewAcceptanceCriteria) > 0 {
		added, err := normalizeAcceptanceCriteria(input.NewAcceptanceCriteria)
		if err != nil {
			return Task{}, err
		}
		current.AcceptanceCriteria = append(current.AcceptanceCriteria, added...)
	}
	for i := range current.AcceptanceCriteria {
		current.AcceptanceCriteria[i].Satisfied = false
	}
	updated, err := s.repo.Reopen(ctx, input.TaskID, reason, current.AcceptanceCriteria, s.clock.Now())
	if err != nil {
		return Task{}, fmt.Errorf("reopen task: %w", err)
	}
	s.onChange.Notify(ctx, updated.ProjectID)
	return updated, nil
}

// resolvePartial computes the partial tracking state applied by a status
// update. Terminal statuses clear tracking; other updates keep the current
// values unless new ones are supplied.
func (s *Service) resolvePartial(ctx context.Context, current Task, input UpdateStatusInput) (*float64, *core.DecisionID, error) {
	if IsTerminal(input.Status) {
		if input.CompletionRatio != nil || input.PartialReasonDecisionID != nil {
			return nil, nil, fmt.Errorf(
				"%w: terminal status %s cannot carry partial delivery",
				core.ErrInvalidInput,
				input.Status,
			)
		}
		return nil, nil, nil
	}

	if input.CompletionRatio == nil {
		if input.PartialReasonDecisionID != nil {
			return nil, nil, fmt.Errorf("%w: partial reason requires a completion ratio", core.ErrInvalidInput)
		}
		return cloneRatio(current.CompletionRatio), cloneDecisionID(current.PartialReasonDecisionID), nil
	}

	ratio := *input.CompletionRatio
	if err := ValidateCompletionRatio(ratio); err != nil {
		return nil, nil, err
	}
	if input.PartialReasonDecisionID == nil {
		if strings.TrimSpace(input.Summary) == "" {
			return nil, nil, fmt.Errorf("%w: partial delivery without a decision requires a remaining-work summary", core.ErrInvalidInput)
		}
		return &ratio, nil, nil
	}

	reason := *input.PartialReasonDecisionID
	if err := s.validatePartialReason(ctx, current.ProjectID, reason); err != nil {
		return nil, nil, err
	}
	return &ratio, &reason, nil
}

// validatePartialReason ensures the linked decision exists in the task's
// project and was accepted before it justifies deferred scope.
func (s *Service) validatePartialReason(ctx context.Context, projectID core.ProjectID, id core.DecisionID) error {
	if !id.Valid() {
		return fmt.Errorf("%w: partial reason decision id is required", core.ErrInvalidInput)
	}

	found, err := s.decisions.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("load partial reason decision: %w", err)
	}
	if found.ProjectID != projectID {
		return fmt.Errorf("%w: partial reason decision %s belongs to another project", core.ErrConflict, found.Number)
	}
	if found.Status != decision.StatusAccepted {
		return fmt.Errorf(
			"%w: partial reason decision %s is %s; an accepted decision is required",
			core.ErrInvalidInput,
			found.Number,
			found.Status,
		)
	}
	return nil
}

// UpdateInfo updates a task's editable metadata. It never changes lifecycle
// status, claim metadata, or the last status summary.
func (s *Service) UpdateInfo(ctx context.Context, input UpdateInfoInput) (Task, error) {
	if !input.TaskID.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}
	if input.Title == nil && input.Description == nil && input.PathScopes == nil &&
		input.AcceptanceCriteria == nil && input.ParentID == nil && !input.ClearParent &&
		input.ReleaseID == nil && !input.ClearRelease && input.DecisionIDs == nil {
		return Task{}, fmt.Errorf("%w: at least one task field is required", core.ErrInvalidInput)
	}
	if input.ParentID != nil && input.ClearParent {
		return Task{}, fmt.Errorf("%w: parent id and clear parent are mutually exclusive", core.ErrInvalidInput)
	}
	if input.ReleaseID != nil && input.ClearRelease {
		return Task{}, fmt.Errorf("%w: release id and clear release are mutually exclusive", core.ErrInvalidInput)
	}

	update := InfoUpdate{
		ParentID:     input.ParentID,
		ClearParent:  input.ClearParent,
		ReleaseID:    input.ReleaseID,
		ClearRelease: input.ClearRelease,
	}
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return Task{}, fmt.Errorf("%w: title is required", core.ErrInvalidInput)
		}
		update.Title = &title
	}
	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)
		update.Description = &description
	}
	if input.PathScopes != nil {
		pathScopes, err := normalizePathScopes(*input.PathScopes)
		if err != nil {
			return Task{}, err
		}
		update.PathScopes = &pathScopes
	}
	if input.AcceptanceCriteria != nil {
		acceptanceCriteria, err := normalizeAcceptanceCriteria(*input.AcceptanceCriteria)
		if err != nil {
			return Task{}, err
		}
		update.AcceptanceCriteria = &acceptanceCriteria
	}

	current, err := s.repo.Get(ctx, input.TaskID)
	if err != nil {
		return Task{}, fmt.Errorf("load task: %w", err)
	}
	if err := s.validateParent(ctx, current.ProjectID, current.ID, input.ParentID); err != nil {
		return Task{}, err
	}
	if err := s.validateRelease(ctx, current.ProjectID, input.ReleaseID); err != nil {
		return Task{}, err
	}
	if input.DecisionIDs != nil {
		seen := make(map[core.DecisionID]bool)
		existing := make(map[core.DecisionID]bool, len(current.DecisionIDs))
		for _, id := range current.DecisionIDs {
			existing[id] = true
		}
		ids := make([]core.DecisionID, 0, len(*input.DecisionIDs))
		for _, id := range *input.DecisionIDs {
			if seen[id] {
				continue
			}
			if !existing[id] {
				if !id.Valid() {
					return Task{}, fmt.Errorf("%w: decision reference id is required", core.ErrInvalidInput)
				}
				found, err := s.decisions.Get(ctx, id)
				if err != nil {
					return Task{}, fmt.Errorf("load referenced decision: %w", err)
				}
				if found.ProjectID != current.ProjectID {
					return Task{}, fmt.Errorf("%w: referenced decision belongs to another project", core.ErrConflict)
				}
				if found.Status != decision.StatusAccepted {
					return Task{}, fmt.Errorf("%w: referenced decision must be accepted", core.ErrInvalidInput)
				}
			}
			seen[id] = true
			ids = append(ids, id)
		}
		update.DecisionIDs = &ids
	}

	updated, err := s.repo.UpdateInfo(ctx, input.TaskID, update, s.clock.Now())
	if err != nil {
		return Task{}, fmt.Errorf("update task info: %w", err)
	}
	s.onChange.Notify(ctx, updated.ProjectID)
	return updated, nil
}

// Delete removes a task that has no child tasks.
func (s *Service) Delete(ctx context.Context, id core.TaskID) error {
	if !id.Valid() {
		return fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}

	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("load task: %w", err)
	}

	hasChildren, err := s.repo.HasChildren(ctx, id)
	if err != nil {
		return fmt.Errorf("check task children: %w", err)
	}
	if hasChildren {
		return fmt.Errorf("%w: task has child tasks; reparent or delete them first", core.ErrConflict)
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	s.onChange.Notify(ctx, existing.ProjectID)
	return nil
}

// Bundle loads a task with its parent and direct children for agent context.
func (s *Service) Bundle(ctx context.Context, id core.TaskID) (ExecutionBundle, error) {
	if !id.Valid() {
		return ExecutionBundle{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}

	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return ExecutionBundle{}, fmt.Errorf("load task: %w", err)
	}

	bundle := ExecutionBundle{
		Task:     current,
		Children: make([]Task, 0),
	}
	for _, id := range current.DecisionIDs {
		original, err := s.decisions.Get(ctx, id)
		if err != nil {
			return ExecutionBundle{}, fmt.Errorf("load referenced decision: %w", err)
		}
		effective := original
		seen := map[core.DecisionID]bool{original.ID: true}
		for effective.SupersededByID != nil {
			if effective.Status != decision.StatusSuperseded {
				return ExecutionBundle{}, fmt.Errorf("%w: invalid decision supersession chain", core.ErrConflict)
			}
			next := *effective.SupersededByID
			if seen[next] {
				return ExecutionBundle{}, fmt.Errorf("%w: decision supersession cycle", core.ErrConflict)
			}
			seen[next] = true
			effective, err = s.decisions.Get(ctx, next)
			if err != nil {
				return ExecutionBundle{}, fmt.Errorf("load superseding decision: %w", err)
			}
			if effective.ProjectID != current.ProjectID {
				return ExecutionBundle{}, fmt.Errorf("%w: superseding decision belongs to another project", core.ErrConflict)
			}
		}
		if original.ProjectID != current.ProjectID || effective.Status != decision.StatusAccepted {
			return ExecutionBundle{}, fmt.Errorf("%w: referenced decision has no accepted effective decision", core.ErrConflict)
		}
		bundle.RelatedDecisions = append(bundle.RelatedDecisions, RelatedDecision{Referenced: original, Effective: effective})
	}
	if current.ParentID != nil {
		parent, err := s.repo.Get(ctx, *current.ParentID)
		if err != nil {
			return ExecutionBundle{}, fmt.Errorf("load parent task: %w", err)
		}
		if parent.ProjectID != current.ProjectID {
			return ExecutionBundle{}, fmt.Errorf("%w: parent task belongs to another project", core.ErrConflict)
		}
		bundle.Parent = &parent
	}

	tasks, err := s.repo.List(ctx, current.ProjectID, nil)
	if err != nil {
		return ExecutionBundle{}, fmt.Errorf("list task children: %w", err)
	}
	for _, candidate := range tasks {
		if candidate.ParentID != nil && *candidate.ParentID == current.ID {
			bundle.Children = append(bundle.Children, candidate)
		}
	}
	return bundle, nil
}

// validateParent ensures parentID exists in projectID and, when taskID is set,
// that assigning it would not create a cycle.
func (s *Service) validateParent(ctx context.Context, projectID core.ProjectID, taskID core.TaskID, parentID *core.TaskID) error {
	if parentID == nil {
		return nil
	}
	if !parentID.Valid() {
		return fmt.Errorf("%w: parent task id is invalid", core.ErrInvalidInput)
	}

	seen := make(map[core.TaskID]bool)
	if taskID.Valid() {
		seen[taskID] = true
	}

	current := *parentID
	for {
		if seen[current] {
			return fmt.Errorf("%w: parent task would create a cycle", core.ErrInvalidInput)
		}
		seen[current] = true

		parent, err := s.repo.Get(ctx, current)
		if err != nil {
			return fmt.Errorf("load parent task %s: %w", current, err)
		}
		if parent.ProjectID != projectID {
			return fmt.Errorf("%w: parent task belongs to another project", core.ErrInvalidInput)
		}
		if parent.ParentID == nil {
			return nil
		}
		current = *parent.ParentID
	}
}

func normalizeAgent(agent AgentInfo) AgentInfo {
	return AgentInfo{
		Label:     strings.TrimSpace(agent.Label),
		Harness:   strings.TrimSpace(agent.Harness),
		Model:     strings.TrimSpace(agent.Model),
		SessionID: strings.TrimSpace(agent.SessionID),
		Takeover:  agent.Takeover,
	}
}

// validateRelease ensures a release exists in the task's project.
func (s *Service) validateRelease(ctx context.Context, projectID core.ProjectID, releaseID *core.ReleaseID) error {
	if releaseID == nil {
		return nil
	}
	if !releaseID.Valid() {
		return fmt.Errorf("%w: release id is invalid", core.ErrInvalidInput)
	}
	if s.releases == nil {
		return fmt.Errorf("release lookup is not configured")
	}

	found, err := s.releases.Get(ctx, *releaseID)
	if err != nil {
		return fmt.Errorf("load release: %w", err)
	}
	if found.ProjectID != projectID {
		return fmt.Errorf("%w: release %s belongs to another project", core.ErrInvalidInput, found.Number)
	}
	return nil
}

func cloneReleaseID(value *core.ReleaseID) *core.ReleaseID {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

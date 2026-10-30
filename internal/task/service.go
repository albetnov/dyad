package task

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// Service implements task use cases.
type Service struct {
	repo  Repository
	clock core.Clock
}

// NewService constructs a task service.
func NewService(repo Repository, clock core.Clock) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, clock: clock}
}

// AddInput describes a new task.
type AddInput struct {
	ProjectID   core.ProjectID
	ParentID    *core.TaskID
	Title       string
	Description string
}

// ListInput filters tasks in a project.
type ListInput struct {
	ProjectID core.ProjectID
	Status    *Status
}

// ClaimInput describes an agent claim.
type ClaimInput struct {
	TaskID  core.TaskID
	AgentID string
}

// UpdateStatusInput describes a task status change.
type UpdateStatusInput struct {
	TaskID  core.TaskID
	Actor   string
	Status  Status
	Summary string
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

	if input.ParentID != nil {
		if !input.ParentID.Valid() {
			return Task{}, fmt.Errorf("%w: parent task id is invalid", core.ErrInvalidInput)
		}
		parent, err := s.repo.Get(ctx, *input.ParentID)
		if err != nil {
			return Task{}, fmt.Errorf("load parent task: %w", err)
		}
		if parent.ProjectID != input.ProjectID {
			return Task{}, fmt.Errorf("%w: parent task belongs to another project", core.ErrInvalidInput)
		}
	}

	now := s.clock.Now()
	created, err := s.repo.Create(ctx, Task{
		ProjectID:   input.ProjectID,
		ParentID:    input.ParentID,
		Title:       title,
		Description: strings.TrimSpace(input.Description),
		Status:      StatusUnassigned,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return Task{}, fmt.Errorf("create task: %w", err)
	}
	return created, nil
}

// List returns tasks for a project, optionally filtered by status.
func (s *Service) List(ctx context.Context, input ListInput) ([]Task, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.Status != nil && !input.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid status %q", core.ErrInvalidInput, *input.Status)
	}

	tasks, err := s.repo.List(ctx, input.ProjectID, input.Status)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	return tasks, nil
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

// Claim atomically assigns an unassigned task to an agent.
func (s *Service) Claim(ctx context.Context, input ClaimInput) (Task, error) {
	if !input.TaskID.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}

	agentID := strings.TrimSpace(input.AgentID)
	if agentID == "" {
		return Task{}, fmt.Errorf("%w: agent id is required", core.ErrInvalidInput)
	}

	current, err := s.repo.Get(ctx, input.TaskID)
	if err != nil {
		return Task{}, fmt.Errorf("load task: %w", err)
	}
	if current.Status != StatusUnassigned {
		return Task{}, fmt.Errorf("%w: task %s is %s", core.ErrConflict, current.ID, current.Status)
	}
	if current.ClaimedBy != nil && strings.TrimSpace(*current.ClaimedBy) != "" {
		return Task{}, fmt.Errorf("%w: task %s is already claimed", core.ErrConflict, current.ID)
	}

	claimed, err := s.repo.Claim(ctx, input.TaskID, agentID, s.clock.Now())
	if err != nil {
		return Task{}, fmt.Errorf("claim task: %w", err)
	}
	return claimed, nil
}

// UpdateStatus applies a validated status transition.
func (s *Service) UpdateStatus(ctx context.Context, input UpdateStatusInput) (Task, error) {
	if !input.TaskID.Valid() {
		return Task{}, fmt.Errorf("%w: task id is required", core.ErrInvalidInput)
	}

	actor := strings.TrimSpace(input.Actor)
	if actor == "" {
		return Task{}, fmt.Errorf("%w: actor is required", core.ErrInvalidInput)
	}
	if !input.Status.Valid() {
		return Task{}, fmt.Errorf("%w: invalid status %q", core.ErrInvalidInput, input.Status)
	}

	current, err := s.repo.Get(ctx, input.TaskID)
	if err != nil {
		return Task{}, fmt.Errorf("load task: %w", err)
	}
	if !CanTransition(current.Status, input.Status) {
		return Task{}, fmt.Errorf("%w: %s -> %s", core.ErrInvalidTransition, current.Status, input.Status)
	}
	if current.Status == StatusInProgress && current.ClaimedBy != nil && *current.ClaimedBy != actor {
		return Task{}, fmt.Errorf("%w: task is claimed by %s", core.ErrForbidden, *current.ClaimedBy)
	}

	updated, err := s.repo.UpdateStatus(
		ctx,
		input.TaskID,
		current.Status,
		input.Status,
		strings.TrimSpace(input.Summary),
		s.clock.Now(),
	)
	if err != nil {
		return Task{}, fmt.Errorf("update task status: %w", err)
	}
	return updated, nil
}

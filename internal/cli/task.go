package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// TaskDeps carries the task use cases used by the CLI. The app fills in the
// current project before calling the service.
type TaskDeps struct {
	Add          func(context.Context, task.AddInput) (task.Task, error)
	Get          func(context.Context, core.TaskID) (task.Task, error)
	List         func(context.Context, task.ListInput) ([]task.Task, error)
	Claim        func(context.Context, task.ClaimInput) (task.Task, error)
	Start        func(context.Context, core.TaskID, string, task.AgentInfo) (bundle.Bundle, error)
	Complete     func(context.Context, core.TaskID, string, string) (task.Task, error)
	UpdateStatus func(context.Context, task.UpdateStatusInput) (task.Task, error)
	UpdateInfo   func(context.Context, task.UpdateInfoInput) (task.Task, error)
	Delete       func(context.Context, core.TaskID) error
	Bundle       func(context.Context, core.TaskID) (bundle.Bundle, error)
}

func newTaskCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "task",
		Short: "Create and manage tasks in the current project",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newTaskAddCommand(deps),
		newTaskListCommand(deps),
		newTaskClaimCommand(deps),
		newTaskStartCommand(deps),
		newTaskCompleteCommand(deps),
		newTaskUpdateCommand(deps),
		newTaskEditCommand(deps),
		newTaskDeleteCommand(deps),
		newTaskBundleCommand(deps),
	)
	return cmd
}

// parseTaskRef resolves a public number and keeps it for report output.
func parseTaskRef(deps Deps, ctx context.Context, value string) (core.TaskID, core.TaskNumber, error) {
	number, err := core.ParseTaskNumber(value)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid task number: %w", err)
	}
	if deps.Resolve.Task == nil {
		return 0, 0, fmt.Errorf("task resolution is not configured")
	}
	id, err := deps.Resolve.Task(ctx, number)
	if err != nil {
		return 0, 0, fmt.Errorf("resolve task %s: %w", number, err)
	}
	return id, number, nil
}

func parseTaskIDArg(deps Deps, ctx context.Context, value string) (core.TaskID, error) {
	id, _, err := parseTaskRef(deps, ctx, value)
	return id, err
}

func parseParentID(deps Deps, ctx context.Context, value string) (*core.TaskID, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	id, err := parseTaskIDArg(deps, ctx, value)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func parseOptionalStatus(value string) (*task.Status, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	status, err := task.ParseStatus(value)
	if err != nil {
		return nil, err
	}
	return &status, nil
}

func parseRequiredStatus(value string) (task.Status, error) {
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%w: --status is required", core.ErrInvalidInput)
	}
	return task.ParseStatus(value)
}

func acceptanceCriteriaFromText(values []string) []task.AcceptanceCriterion {
	criteria := make([]task.AcceptanceCriterion, 0, len(values))
	for _, value := range values {
		text := strings.TrimSpace(value)
		satisfied := false
		switch {
		case strings.HasPrefix(strings.ToLower(text), "[x]"):
			satisfied = true
			text = strings.TrimSpace(text[3:])
		case strings.HasPrefix(text, "[ ]"):
			text = strings.TrimSpace(text[3:])
		}
		if text == "" {
			continue
		}
		criteria = append(criteria, task.AcceptanceCriterion{Text: text, Satisfied: satisfied})
	}
	return criteria
}
